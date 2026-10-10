package handlers

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/container"
	"github.com/tjblackheart/tpg/proxy"
	"github.com/tjblackheart/tpg/tools"
)

// dim parses a dimension query param, clamped to a sane range.
func dim(r *http.Request, key string, fallback uint16) uint16 {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || n <= 0 {
		return fallback
	}
	switch key {
	case "cols":
		return uint16(min(max(n, 20), 500))
	default: // rows
		return uint16(min(max(n, 5), 100))
	}
}

// validResumeToken bounds session tokens: long hex only, so the id is
// unguessable (it doubles as the resume capability) and safe for
// docker --name. Anything else gets a fresh server-side id (no resume).
var validResumeTokenRe = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)

// WS accepts a websocket connection and proxies it into a container.
func (h Handler) WS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Errorf("ws: %v", err)
		return
	}
	// NOTE: no deferred Close here — proxy owns closing (GoingAway on
	// teardown). Closing again here only logs "use of closed network
	// connection" noise. The error paths below close explicitly because
	// proxy never ran there.

	// Resume token doubles as the session id (client-generated, validated
	// above). Same token + live shell = reattach, no new container.
	token := r.URL.Query().Get("resume")
	if !validResumeTokenRe.MatchString(token) {
		token = tools.ID()
	}

	// Terminal dimensions from the browser (fit at connect). They sync
	// both ends: host PTY via proxy, container PTY via TP_COLS/TP_ROWS
	// (applied by stty in tpg-bashrc — docker exec has no size flag).
	cols := dim(r, "cols", 80)
	rows := dim(r, "rows", 24)
	env := []string{
		"TP_COLS=" + strconv.Itoa(int(cols)),
		"TP_ROWS=" + strconv.Itoa(int(rows)),
	}

	// Sticky resume: live shell for this token → pipe the new WS onto
	// the existing master. No new container, no new shell.
	if h.serveResume(r.Context(), conn, token) {
		return
	}
	h.serveFresh(r.Context(), conn, token, env, rows, cols)
}

// serveResume pipes a new connection onto a live shell for token.
// Reports whether it resumed (false = no live shell, caller goes fresh).
func (h Handler) serveResume(ctx context.Context, conn *websocket.Conn, token string) bool {
	s, epoch, prev, ok := h.sm.Reattach(token, conn)
	if !ok {
		return false
	}
	if prev != nil {
		prev() // steal: drop the previous attachment (stale tab)
	}
	log.Infof("ws: resumed session %s", token)
	// Redraw the prompt: the shell sits idle with nothing to say and the
	// fresh terminal is blank (early keystrokes may even predate Attach).
	// Ctrl+L reprints the prompt without executing anything — no history
	// entry, no log noise. Reliable now: the session pump is the only
	// master reader, so no stale reader can eat the redraw.
	_, _ = s.Master.Write([]byte{0x0c})
	proxy.WriteLoop(ctx, conn, s.Master)
	h.sm.Detach(token, epoch)
	return true
}

// serveFresh creates a session + shell and pipes until disconnect.
// Disconnect detaches (grace hold), it does not recycle — the sweeper
// recycles after GracePeriod.
func (h Handler) serveFresh(ctx context.Context, conn *websocket.Conn, token string, env []string, rows, cols uint16) {
	sess, err := h.sm.Create(token)
	if err != nil {
		// At capacity: turn the client away with "try again later"
		// rather than oversubscribing the host. Frontend shows the
		// disconnect line; user reloads to retry.
		if errors.Is(err, container.ErrPoolExhausted) {
			log.Warnf("ws: pool exhausted, turning client away")
			conn.Close(websocket.StatusTryAgainLater, "server busy, try again")
			return
		}
		log.Errorf("ws: session: %v", err)
		conn.Close(websocket.StatusInternalError, "no container available")
		return
	}
	// NOTE: no Done-on-return anymore — disconnect detaches (grace hold),
	// it does not recycle. The sweeper recycles after GracePeriod.

	log.Infof("ws: establishing new session %s", sess.ID)

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/tpg-bashrc", "-i")
	p := proxy.New(cmd, rows, cols)
	master, err := p.Start()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "proxy error")
		log.Errorf("ws: proxy start: %v", err)
		h.sm.Done(token) // shell never started: recycle container now
		return
	}

	epoch, ok := h.sm.AttachShell(token, cmd, master, conn)
	if !ok {
		// Record vanished mid-start (shutdown raced us): tear down.
		// No pool action — Close already handled the container.
		master.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		go cmd.Wait() // reap, don't hang the handler on the way out
		conn.Close(websocket.StatusInternalError, "proxy error")
		return
	}
	go func() {
		cmd.Wait()
		h.sm.ShellDied(token, cmd)
	}()
	h.sm.PumpShell(sess)

	proxy.WriteLoop(ctx, conn, master)
	h.sm.Detach(token, epoch)
}
