package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/pkg/container"
	"github.com/tjblackheart/tpg/pkg/proxy"
	"github.com/tjblackheart/tpg/pkg/session"
)

// WS accepts a websocket connection and proxies it into a container.
func (h Handler) WS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Errorf("ws: %v", err)
		return
	}
	// no need to close: handled by the proxy

	// "resume" is the session id and is used to reattach the container
	id := session.ID(r.URL.Query().Get("resume"))
	if !id.Valid() {
		id = session.NewID()
	}

	cols := dim(r, "cols", 80)
	rows := dim(r, "rows", 24)
	env := []string{
		"TP_COLS=" + strconv.Itoa(int(cols)),
		"TP_ROWS=" + strconv.Itoa(int(rows)),
	}

	taskID := h.currentTaskID(r)
	log.Debugf("ws: connect %s (%s) %dx%d", id, taskID, cols, rows)

	if h.serveResume(r.Context(), conn, id) {
		return
	}

	h.serveFresh(r.Context(), conn, id, env, rows, cols, taskID)
}

// serveResume pipes a new connection onto a live shell for id.
// It returns whether it could reattach or not.
func (h Handler) serveResume(ctx context.Context, conn *websocket.Conn, id session.ID) bool {
	sess, epoch, prev, ok := h.manager.Reattach(id, conn)
	if !ok {
		return false
	}

	if prev != nil {
		prev() // steal: drop the previous attachment (stale tab)
	}
	log.Infof("ws: resumed session %s", id)
	log.Debugf("ws: resumed attach %s epoch=%d steal=%t", id, epoch, prev != nil)

	// force prompt redraw/reset (ctrl+l)
	_, _ = sess.Master.Write([]byte{0x0c})

	proxy.WriteLoop(ctx, conn, sess.Master, sess.AppendLine)
	h.manager.Detach(id, epoch)

	return true
}

// serveFresh creates a session + shell, seeds taskID, and pipes until disconnect.
func (h Handler) serveFresh(ctx context.Context, conn *websocket.Conn, id session.ID, env []string, rows, cols uint16, taskID string) {
	sess, err := h.manager.Create(id)
	if err != nil {
		// Pool is exhausted: deny connect
		// TODO: communicate this to the user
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
		h.manager.Done(id) // never attached: recycle container
		return
	}

	if err := s.Apply(sess.Container, id.String()); err != nil {
		log.Errorf("ws: seed %s: %v", taskID, err)
		conn.Close(websocket.StatusInternalError, "could not prepare the drill")
		h.manager.Done(id)
		return
	}

	log.Debugf("ws: seeded %s for %s", taskID, id)
	log.Infof("ws: establishing new session %s (%s)", id, taskID)

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/tpg-bashrc", "-i")
	p := proxy.New(cmd, rows, cols)

	master, err := p.Start()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "proxy error")
		log.Errorf("ws: proxy start: %v", err)
		h.manager.Done(id) // shell never started: recycle container
		return
	}

	epoch, ok := h.manager.AttachShell(id, cmd, master, conn)
	if !ok {
		master.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		go cmd.Wait() // reap, don't hang the handler on the way out
		conn.Close(websocket.StatusInternalError, "proxy error")
		return
	}

	log.Debugf("ws: attached %s epoch=%d", id, epoch)

	go func() {
		cmd.Wait()
		h.manager.ShellDied(id, cmd)
	}()

	h.manager.PumpShell(sess)
	proxy.WriteLoop(ctx, conn, master, sess.AppendLine)
	h.manager.Detach(id, epoch)
}
