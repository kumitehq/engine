package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/kumitehq/engine/pkg/container"
	"github.com/kumitehq/engine/pkg/proxy"
	"github.com/kumitehq/engine/pkg/scenario"
	"github.com/kumitehq/engine/pkg/session"
)

// WS accepts a websocket connection and proxies it into a container.
func (h Handler) WS(w http.ResponseWriter, r *http.Request) {
	// "resume" is the session ID used to reattach the container.
	sessionID := session.ID(r.URL.Query().Get("resume"))

	resume := sessionID.IsValid()
	if !resume {
		sessionID = session.NewID()
	}

	// A draining engine only serves reconnects.
	if !resume && h.IsDraining() {
		http.Error(w, "The server is restarting. Please try again later.", http.StatusServiceUnavailable)
		return
	}

	// Plain HTTP hits (bots, probes, stale pages) are not errors. Answer the
	// upgrade challenge and skip the noisy Accept error.
	if !isWebSocketUpgrade(r) {
		w.Header().Set("Upgrade", "websocket")
		http.Error(w, "WebSocket upgrade required.", http.StatusUpgradeRequired)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Debugf("ws: handshake rejected: %v", err)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go keepAlive(ctx, conn, 30*time.Second)

	cols := dim(r, "cols", 80)
	rows := dim(r, "rows", 24)
	env := []string{
		"KE_COLS=" + strconv.Itoa(int(cols)),
		"KE_ROWS=" + strconv.Itoa(int(rows)),
	}

	scenarioID := h.currentScenarioID(r)
	log.Debug("ws: connect", "id", sessionID, "scenario", scenarioID, "cols", cols, "rows", rows)

	// Force a reseed if the sandbox changed
	var reseeded bool
	if resume {
		if h.sandboxChanged(sessionID, scenarioID) {
			log.Infof("ws: sandbox changed for %s, starting a new container", sessionID)
			h.manager.Abandon(sessionID)
		} else {
			reseeded = h.reseedIfStale(sessionID, scenarioID)
		}
	}

	if h.serveResume(ctx, conn, sessionID, reseeded) {
		return
	}

	// A resume that found no session must not start one while draining.
	if h.IsDraining() {
		_ = conn.Close(websocket.StatusTryAgainLater, "The server is restarting. Please try again later.")
		return
	}

	// If serveResume fails while the session still exists, drop it so the container name it holds is free
	// for a new one. Abandon kills and removes synchronously.
	h.manager.Abandon(sessionID)
	h.serveFresh(ctx, conn, sessionID, env, rows, cols, scenarioID)
}

// serveResume pipes a new connection onto a live shell for sessionID.
// It returns whether it could reattach or not.
func (h Handler) serveResume(ctx context.Context, conn *websocket.Conn, sessionID session.ID, reseeded bool) bool {
	sess, epoch, prev, ok := h.manager.Reattach(sessionID, conn)
	if !ok {
		return false
	}

	if prev != nil {
		prev() // drop the stale attachment
	}

	log.Info("ws: resume", "id", sessionID)
	log.Debug("ws: resume", "id", sessionID, "epoch", epoch, "steal", prev != nil)

	if reseeded {
		// suspend any foreground leftovers via CTRL+Z
		_, _ = sess.Master.Write([]byte("\x1a\n"))
	} else {
		// don't type into whatever is running
		_, _ = sess.Master.Write([]byte{0x0c})
	}

	proxy.WriteLoop(ctx, conn, sess.Master, sess.Touch, sess.AppendLine)
	h.manager.Detach(sessionID, epoch)

	return true
}

// serveFresh creates a session + shell, seeds scenarioID, and pipes until disconnect.
func (h Handler) serveFresh(ctx context.Context, conn *websocket.Conn, sessionID session.ID, env []string, rows, cols uint16, scenarioID string) {
	s, err := h.scenarios().Get(scenarioID)
	if err != nil {
		log.Errorf("ws: seed: unknown scenario %q", scenarioID)
		conn.Close(websocket.StatusInternalError, "This task is no longer available. Pick another from the catalogue.")
		return
	}

	sess, err := h.manager.Create(sessionID, s.Sandbox())
	if err != nil {
		if errors.Is(err, container.ErrPoolExhausted) {
			log.Warnf("ws: pool exhausted, turning client away")
			conn.Close(websocket.StatusTryAgainLater, "Resources exhausted. Please try again later.")
			return
		}
		log.Errorf("ws: session: %v", err)

		conn.Close(websocket.StatusInternalError, "Could not start a session. Please try again later.")

		return
	}

	if err := s.Apply(sess.Container, sessionID.String()); err != nil {
		log.Errorf("ws: seed %s: %v", scenarioID, err)
		conn.Close(websocket.StatusInternalError, "Could not prepare this task. Please try again later.")
		h.manager.Abandon(sessionID) // Discard this one to not fail later.
		return
	}

	// Reports read executed commands, not raw keystrokes. Start each fresh
	// scenario with an empty history.
	_ = sess.Container.ExecNoninteractive("sh", "-c", ": > /tmp/.kumite-history").Run()

	h.manager.SetScenario(sessionID, scenarioID)
	log.Infof("ws: establishing new session %s (%s)", sessionID, scenarioID)

	cmd := sess.Container.Exec(env, "bash", "--rcfile", "/etc/kumite-bashrc", "-i")
	p := proxy.New(cmd, rows, cols)

	master, err := p.Start()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "The session stopped responding. Reload to reconnect.")
		log.Errorf("ws: proxy start: %v", err)
		h.manager.Done(sessionID) // shell never started: recycle container
		return
	}

	epoch, ok := h.manager.AttachShell(sessionID, cmd, master, conn)
	if !ok {
		master.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		go cmd.Wait() // collect the exit without blocking the handler
		conn.Close(websocket.StatusInternalError, "The session stopped responding. Reload to reconnect.")
		return
	}

	go func() {
		cmd.Wait()
		h.manager.ShellDied(sessionID, cmd)
	}()

	h.manager.StartOutput(sess)
	proxy.WriteLoop(ctx, conn, master, sess.Touch, sess.AppendLine)
	h.manager.Detach(sessionID, epoch)
}

// sandboxChanged reports whether the live session's container was built for a
// different sandbox than the scenario now names. A plain drill cannot become a
// devops drill by reseeding; the tools live in the image.
func (h Handler) sandboxChanged(sessionID session.ID, scenarioID string) bool {
	s, err := h.scenarios().Get(scenarioID)
	if err != nil {
		return false
	}
	sess, ok := h.manager.Lookup(sessionID)
	if !ok {
		return false
	}
	return specDiffers(sess, s)
}

// specDiffers compares a live session to a scenario's sandbox.
func specDiffers(sess *session.Session, s *scenario.Scenario) bool {
	return sess.Container != nil && !container.Equals(sess.Container.Spec, s.Sandbox())
}

// reseedIfStale brings a resumable container up to the scenario the cookie now
// names. The shell survives; PROMPT_COMMAND moves it to the new cwd.
func (h Handler) reseedIfStale(sessionID session.ID, scenarioID string) bool {
	seeded, ok := h.manager.Scenario(sessionID)
	if !ok || seeded == "" || seeded == scenarioID {
		return false
	}

	s, err := h.scenarios().Get(scenarioID)
	if err != nil {
		return false
	}

	sess, ok := h.manager.Lookup(sessionID)
	if !ok || sess.Container == nil {
		return false
	}

	log.Infof("ws: reseed %s: %s -> %s", sessionID, seeded, scenarioID)
	if err := s.Apply(sess.Container, sessionID.String()); err != nil {
		log.Errorf("ws: reseed %s: %v", sessionID, err)
		return false
	}

	h.manager.SetScenario(sessionID, scenarioID)
	return true
}

// keepAlive pings the browser so a silently dropped connection is noticed and
// cleaned up right away instead of waiting for a timeout.
func keepAlive(ctx context.Context, conn *websocket.Conn, d time.Duration) {
	t := time.NewTicker(d)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				conn.Close(websocket.StatusGoingAway, "heartbeat timeout")
				return
			}
		}
	}
}

// isWebSocketUpgrade reports whether the request carries the WebSocket
// handshake headers. coder/websocket still validates the key, origin and
// HTTP version inside Accept.
func isWebSocketUpgrade(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		headerHasToken(r.Header.Get("Connection"), "upgrade") &&
		headerHasToken(r.Header.Get("Upgrade"), "websocket")
}

// headerHasToken reports whether a comma-separated header carries want,
// case-insensitively.
func headerHasToken(value, want string) bool {
	for _, part := range strings.Split(value, ",") {
		if strings.EqualFold(strings.TrimSpace(part), want) {
			return true
		}
	}
	return false
}
