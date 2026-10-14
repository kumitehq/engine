package proxy

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/coder/websocket"
	"github.com/creack/pty/v2"
	"github.com/tjblackheart/tpg/pkg/logger"
)

// Fixed terminal size until live resize lands (needs the Docker Engine API).
const (
	ptyRows = 24
	ptyCols = 80
)

var log = logger.New("proxy")

// Proxy tunnels a *exec.Cmd between a host-side PTY and a
// WebSocket connection. The command is expected to run attached to the
// PTY's tty end (e.g. `docker exec -i -t`), which provides line discipline.
type Proxy struct {
	cmd        *exec.Cmd
	rows, cols uint16
}

// New creates a proxy for the given exec command and initial terminal
// size. Size comes from the browser (fit dimensions at connect); the
// container side is synced separately (stty via exec env).
func New(cmd *exec.Cmd, rows, cols uint16) *Proxy {
	if rows == 0 {
		rows = ptyRows
	}
	if cols == 0 {
		cols = ptyCols
	}
	return &Proxy{cmd: cmd, rows: rows, cols: cols}
}

// WriteLoop forwards browser input to an already-running master until the
// connection dies. Reading is owned by the session pump — never read the
// master here, or output splits across readers.
func WriteLoop(ctx context.Context, ws *websocket.Conn, master *os.File) {
	lastLine := ""
	for {
		_, msg, err := ws.Read(ctx)
		// TODO: clean, trim, validate, verdict
		if len(msg) > 0 {
			if msg[0] != '\r' {
				lastLine += string(msg)
			} else {
				log.Infof("got line: %s", lastLine)
				lastLine = ""
			}
		}

		if err != nil {
			return
		}
		if _, err := master.Write(msg); err != nil {
			return
		}
	}
}

// Start allocates the PTY, attaches the command's stdio to its tty end,
// and starts the command. It returns the master end, which stays open for
// the shell's lifetime — possibly across several WebSocket attachments.
// Close it exactly once when the shell is done.
func (p *Proxy) Start() (*os.File, error) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		return nil, fmt.Errorf("pty open: %w", err)
	}

	if err := pty.Setsize(ptmx, &pty.Winsize{Rows: p.rows, Cols: p.cols}); err != nil {
		tty.Close()
		ptmx.Close()
		return nil, fmt.Errorf("pty size: %w", err)
	}

	p.cmd.Stdin = tty
	p.cmd.Stdout = tty
	p.cmd.Stderr = tty // interactive shells print prompts to stderr

	if err := p.cmd.Start(); err != nil {
		tty.Close()
		ptmx.Close()
		return nil, fmt.Errorf("exec: %w", err)
	}
	// Parent must not hold the tty: otherwise pty reads never see
	// EOF and Wait hangs on disconnect.
	tty.Close()

	return ptmx, nil
}
