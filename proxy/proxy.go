package proxy

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/coder/websocket"
	"github.com/creack/pty/v2"
)

// Fixed terminal size until live resize lands (needs the Docker Engine API).
const (
	ptyRows = 24
	ptyCols = 80
)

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

// Run starts the bidirectional tunnel and blocks until done.
// The command's stdio is attached to the tty end of a host-side PTY,
// which provides line discipline (echo, Enter, editing, signals).
// The pty end is piped to the WebSocket.
func (p *Proxy) Run(ctx context.Context, ws *websocket.Conn) error {
	ptmx, tty, err := pty.Open()
	if err != nil {
		return fmt.Errorf("pty open: %w", err)
	}
	defer ptmx.Close()

	if err := pty.Setsize(ptmx, &pty.Winsize{Rows: p.rows, Cols: p.cols}); err != nil {
		tty.Close()
		return fmt.Errorf("pty size: %w", err)
	}

	p.cmd.Stdin = tty
	p.cmd.Stdout = tty
	p.cmd.Stderr = tty // interactive shells print prompts to stderr

	if err := p.cmd.Start(); err != nil {
		tty.Close()
		return fmt.Errorf("exec: %w", err)
	}
	// Parent must not hold the tty: otherwise pty reads never see
	// EOF and Wait hangs on disconnect.
	tty.Close()

	done := make(chan struct{})

	// pty → websocket (terminal output → browser)
	go func() {
		defer close(done)
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if err != nil {
				// EIO on Linux means the tty side closed — normal teardown.
				ws.Close(websocket.StatusGoingAway, "connection closed")
				return
			}
			if err := ws.Write(ctx, websocket.MessageBinary, buf[:n]); err != nil {
				return
			}
		}
	}()

	// websocket → pty (browser input → terminal)
	go func() {
		for {
			_, msg, err := ws.Read(ctx)
			if err != nil {
				// Browser gone: close pty so the shell gets SIGHUP,
				// exits, and the read loop above terminates.
				ptmx.Close()
				return
			}
			if _, err := ptmx.Write(msg); err != nil {
				return
			}
		}
	}()

	// Server shutdown (or any ctx cancel) must not leave Wait hanging.
	go func() {
		<-ctx.Done()
		if p.cmd.Process != nil {
			p.cmd.Process.Kill()
		}
	}()

	<-done
	p.cmd.Wait()

	return nil
}
