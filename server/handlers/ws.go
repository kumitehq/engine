package handlers

import (
	"net/http"
	"strconv"

	"github.com/coder/websocket"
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

	sess, err := h.sm.Create(tools.ID())
	if err != nil {
		log.Errorf("ws: session: %v", err)
		conn.Close(websocket.StatusInternalError, "no container available")
		return
	}
	defer h.sm.Done(sess.ID)

	log.Infof("ws: establishing new session %s", sess.ID)

	// Terminal dimensions from the browser (fit at connect). They sync
	// both ends: host PTY via proxy, container PTY via TP_COLS/TP_ROWS
	// (applied by stty in tpg-bashrc — docker exec has no size flag).
	cols := dim(r, "cols", 80)
	rows := dim(r, "rows", 24)
	env := []string{
		"TP_COLS=" + strconv.Itoa(int(cols)),
		"TP_ROWS=" + strconv.Itoa(int(rows)),
	}

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/tpg-bashrc", "-i")
	if err := proxy.New(cmd, rows, cols).Run(r.Context(), conn); err != nil {
		conn.Close(websocket.StatusInternalError, "proxy error")
		log.Errorf("ws: proxy.run: %v", err)
		return
	}
}
