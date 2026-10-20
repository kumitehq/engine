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
	// proxy owns closing; closing again here only logs "use of closed network
	// connection" noise. The error paths below close explicitly.

	// The resume param is the session id: same id + live shell reattaches.
	sessionID := r.URL.Query().Get("resume")
	if !utils.ValidSessionID(sessionID) {
		sessionID = utils.NewSessionID()
	}

	// Size from the browser: host PTY via proxy, container PTY via
	// TP_COLS/TP_ROWS (applied by stty in tpg-bashrc; docker exec has no flag).
	cols := dim(r, "cols", 80)
	rows := dim(r, "rows", 24)
	env := []string{
		"TP_COLS=" + strconv.Itoa(int(cols)),
		"TP_ROWS=" + strconv.Itoa(int(rows)),
	}

	taskID := h.currentTaskID(r)
	log.Debugf("ws: connect %s (%s) %dx%d", sessionID, taskID, cols, rows)

	// Live shell for this session: pipe the new WS onto it. Never re-seed,
	// that would wipe mid-flight work.
	if h.serveResume(r.Context(), conn, sessionID) {
		return
	}
	h.serveFresh(r.Context(), conn, sessionID, env, rows, cols, taskID)
}

// serveResume pipes a new connection onto a live shell for sessionID.
// Reports whether it resumed (false = no live shell, caller goes fresh).
func (h Handler) serveResume(ctx context.Context, conn *websocket.Conn, sessionID string) bool {
	sess, epoch, prev, ok := h.manager.Reattach(sessionID, conn)
	if !ok {
		return false
	}

	if prev != nil {
		prev() // steal: drop the previous attachment (stale tab)
	}
	log.Infof("ws: resumed session %s", sessionID)
	log.Debugf("ws: resumed attach %s epoch=%d steal=%t", sessionID, epoch, prev != nil)

	// Redraw the prompt: the fresh terminal is blank. Ctrl+L reprints it
	// without executing anything.
	_, _ = sess.Master.Write([]byte{0x0c})

	proxy.WriteLoop(ctx, conn, sess.Master, sess.AppendLine)
	h.manager.Detach(sessionID, epoch)

	return true
}

// serveFresh creates a session + shell, seeds taskID, and pipes until
// disconnect. A seed failure refuses the connect: a drill without its
// fixtures is unsolvable. Disconnect detaches (grace hold); the sweeper
// recycles.
func (h Handler) serveFresh(ctx context.Context, conn *websocket.Conn, sessionID string, env []string, rows, cols uint16, taskID string) {
	sess, err := h.manager.Create(sessionID)
	if err != nil {
		// At capacity: turn the client away rather than oversubscribe.
		if errors.Is(err, container.ErrPoolExhausted) {
			log.Warnf("ws: pool exhausted, turning client away")
			conn.Close(websocket.StatusTryAgainLater, "server busy, try again")
			return
		}
		log.Errorf("ws: session: %v", err)

		conn.Close(websocket.StatusInternalError, "no container available")

		return
	}

	s, err := h.scenarios.Get(taskID)
	if err != nil {
		log.Errorf("ws: seed: unknown task %q", taskID)
		conn.Close(websocket.StatusInternalError, "unknown drill")
		h.manager.Done(sessionID) // never attached: recycle the fresh container
		return
	}

	if err := s.Apply(sess.Container, sessionID); err != nil {
		log.Errorf("ws: seed %s: %v", taskID, err)
		conn.Close(websocket.StatusInternalError, "could not prepare the drill")
		h.manager.Done(sessionID)
		return
	}

	log.Debugf("ws: seeded %s for %s", taskID, sessionID)
	log.Infof("ws: establishing new session %s (%s)", sess.ID, taskID)

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/tpg-bashrc", "-i")
	p := proxy.New(cmd, rows, cols)

	master, err := p.Start()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "proxy error")
		log.Errorf("ws: proxy start: %v", err)
		h.manager.Done(sessionID) // shell never started: recycle container now
		return
	}

	epoch, ok := h.manager.AttachShell(sessionID, cmd, master, conn)
	if !ok {
		// Record vanished mid-start (shutdown raced us): tear down, no pool
		// action since Close handled the container.
		master.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		go cmd.Wait() // reap, don't hang the handler on the way out
		conn.Close(websocket.StatusInternalError, "proxy error")
		return
	}

	log.Debugf("ws: attached %s epoch=%d", sessionID, epoch)

	go func() {
		cmd.Wait()
		h.manager.ShellDied(sessionID, cmd)
	}()

	h.manager.PumpShell(sess)
	proxy.WriteLoop(ctx, conn, master, sess.AppendLine)
	h.manager.Detach(sessionID, epoch)
}
