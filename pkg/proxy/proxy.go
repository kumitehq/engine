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
	"github.com/tjblackheart/tpg/pkg/logger"
)

// Fixed terminal size until live resize lands (needs the Docker Engine API).
const (
	ptyRows = 24
	ptyCols = 80
)

var (
	log        = logger.New("proxy")
	charFilter = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07]*(?:\x07|\x1b\\))`)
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

// WriteLoop forwards browser input to an already-running master until the
// connection dies. Reading is owned by the session pump. Never read the
// master here, or output splits across readers.
func WriteLoop(ctx context.Context, ws *websocket.Conn, master *os.File, onRecv func(string)) {
	var buf lineBuffer

	for {
		_, msg, err := ws.Read(ctx)
		if err != nil {
			log.Debugf("proxy: read closed: %v", err)
			return
		}

		for _, line := range buf.feed(msg) {
			onRecv(line)
		}

		if _, err := master.Write(msg); err != nil {
			log.Debugf("proxy: write closed: %v", err)
			return
		}
	}
}

// lineBuffer reconstructs the command lines a user types from raw terminal
// input. The tty delivers bytes exactly as typed, so this mirrors the editing
// keys that change the line (backspace, Ctrl+W) and the ones that abandon it
// (Ctrl+C, Ctrl+U).
//
// It does not track a cursor, so Home/End and arrow-key edits mid-line are
// not reflected: their escape sequences are stripped, but the insertion point
// is lost. Tab completion is applied by the shell, so the buffer only ever
// holds the pre-completion text. That is fine for first-token matching,
// which is what the advisory note uses.
type lineBuffer struct {
	line []byte
}

// feed consumes a chunk of input and returns the command lines completed in
// it. A chunk may split a line or hold several; state carries across calls.
func (b *lineBuffer) feed(msg []byte) []string {
	var out []string

	for _, c := range msg {
		switch c {
		case '\r', '\n':
			if s := cleanup(string(b.line)); s != "" {
				out = append(out, s)
			}
			b.line = b.line[:0]
		case 0x03, 0x15: // Ctrl+C, Ctrl+U: abandon the line
			b.line = b.line[:0]
		case 0x17: // Ctrl+W: delete the previous word
			b.line = trimWord(b.line)
		case 0x7f, 0x08: // backspace
			if len(b.line) > 0 {
				b.line = b.line[:len(b.line)-1]
			}
		default:
			b.line = append(b.line, c)
		}
	}

	return out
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

	log.Debugf("proxy: pty started %dx%d pid=%d", p.cols, p.rows, p.cmd.Process.Pid)

	return ptmx, nil
}

func cleanup(s string) string {
	line := charFilter.ReplaceAllString(s, "")

	var b strings.Builder
	for _, r := range line {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}

	return b.String()
}
