package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/pkg/container"
	"github.com/tjblackheart/tpg/pkg/proxy"
	"github.com/tjblackheart/tpg/pkg/utils"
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
	if !utils.ValidToken(token) {
		token = utils.NewToken()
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
	// the existing master. No new container, no new shell, no re-seed:
	// reseeding would wipe work the user is mid-flight on.
	if h.serveResume(r.Context(), conn, token) {
		return
	}
	h.serveFresh(r.Context(), conn, token, env, rows, cols, h.currentTaskID(r))
}

// serveResume pipes a new connection onto a live shell for token.
// Reports whether it resumed (false = no live shell, caller goes fresh).
func (h Handler) serveResume(ctx context.Context, conn *websocket.Conn, token string) bool {
	sess, epoch, prev, ok := h.manager.Reattach(token, conn)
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
	_, _ = sess.Master.Write([]byte{0x0c})

	proxy.WriteLoop(ctx, conn, sess.Master, sess.AppendLine)
	h.manager.Detach(token, epoch)

	return true
}

// serveFresh creates a session + shell and pipes until disconnect.
// Disconnect detaches (grace hold), it does not recycle — the sweeper
// recycles after GracePeriod.
//
// taskID names the drill to seed before the shell starts; failure refuses
// the connect loudly, since a drill that opens without its fixtures is
// unsolvable.
func (h Handler) serveFresh(ctx context.Context, conn *websocket.Conn, token string, env []string, rows, cols uint16, taskID string) {
	sess, err := h.manager.Create(token)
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

	s, err := h.scenarios.Get(taskID)
	if err != nil {
		log.Errorf("ws: seed: unknown task %q", taskID)
		conn.Close(websocket.StatusInternalError, "unknown drill")
		h.manager.Done(token) // never attached: recycle the fresh container
		return
	}

	if err := s.Apply(sess.Container, token); err != nil {
		log.Errorf("ws: seed %s: %v", taskID, err)
		conn.Close(websocket.StatusInternalError, "could not prepare the drill")
		h.manager.Done(token)
		return
	}

	log.Infof("ws: establishing new session %s (%s)", sess.ID, taskID)

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/tpg-bashrc", "-i")
	p := proxy.New(cmd, rows, cols)

	master, err := p.Start()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "proxy error")
		log.Errorf("ws: proxy start: %v", err)
		h.manager.Done(token) // shell never started: recycle container now
		return
	}

	epoch, ok := h.manager.AttachShell(token, cmd, master, conn)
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
		h.manager.ShellDied(token, cmd)
	}()

	h.manager.PumpShell(sess)
	proxy.WriteLoop(ctx, conn, master, sess.AppendLine)
	h.manager.Detach(token, epoch)
}
