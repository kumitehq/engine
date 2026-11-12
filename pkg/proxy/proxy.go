package proxy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode"

	"github.com/coder/websocket"
	"github.com/creack/pty/v2"
	"github.com/tjblackheart/kumite-engine/pkg/logger"
)

// Fixed terminal size until live resize lands (needs the Docker Engine API).
const (
	ptyRows = 24
	ptyCols = 80
)

var (
	log     = logger.New("proxy")
	charsRx = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07]*(?:\x07|\x1b\\))`)
)

// Proxy tunnels a *exec.Cmd between a host-side PTY and a
// WebSocket connection. The command is expected to run attached to the
// PTY's tty end (e.g. `docker exec -i -t`), which provides line discipline.
type Proxy struct {
	cmd        *exec.Cmd
	rows, cols uint16
}

// New creates a proxy for cmd and the initial terminal size. The browser
// sends fit dimensions at connect; the container side is synced separately.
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
// connection dies. Reading is owned by the session pump. Never read the
// master here, or output splits across readers.
func WriteLoop(ctx context.Context, ws *websocket.Conn, master *os.File, onInput func(), onRecv func(string)) {
	var buf lineBuffer

	for {
		_, msg, err := ws.Read(ctx)
		if err != nil {
			log.Debug("read closed", "err", err)
			return
		}

		// Report input before parsing so interactive editing (vim, nano)
		// also counts as activity.
		if onInput != nil {
			onInput()
		}

		for _, line := range buf.feed(msg) {
			onRecv(strings.TrimSpace(line))
		}

		if _, err := master.Write(msg); err != nil {
			log.Debug("write closed", "err", err)
			return
		}
	}
}

// Start allocates the PTY, attaches cmd's stdio to its tty end, and starts
// cmd. The returned master stays open across WebSocket attachments and must
// be closed once when the shell is done.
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

	log.Debug("pty running", "cols", p.cols, "rows", p.rows, "pid", p.cmd.Process.Pid)

	return ptmx, nil
}

// trimWord deletes the word before the cursor and the whitespace separating
// it from the previous word (Ctrl+W).
func trimWord(line []byte) []byte {
	for len(line) > 0 && line[len(line)-1] != ' ' {
		line = line[:len(line)-1]
	}
	for len(line) > 0 && line[len(line)-1] == ' ' {
		line = line[:len(line)-1]
	}
	return line
}

func cleanup(s string) string {
	line := charsRx.ReplaceAllString(s, "")

	var b strings.Builder
	for _, r := range line {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}

	return b.String()
}
