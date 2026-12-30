package session

import (
	"os/exec"
	"testing"
	"time"

	"github.com/kumitehq/engine/pkg/env"

	"github.com/coder/websocket"
	"github.com/kumitehq/engine/pkg/container"
)

func testManager() *Manager {
	// New starts the sweeper (30s tick): harmless here, it no-ops
	// on an empty map long before any assertion runs.
	return NewManager(5)
}

func TestID(t *testing.T) {
	t.Run("NewID", func(t *testing.T) {
		id := NewID()
		if !id.IsValid() {
			t.Errorf("NewID() generated invalid id: %q", id)
		}
	})

	t.Run("Valid", func(t *testing.T) {
		tests := []struct {
			id       string
			expected bool
		}{
			{"1234567890abcdef1234567890abcdef", true},
			{"1234567890abcdef", false},
			{"1234567890ABCDEF1234567890ABCDEF", false},
			{"abc", false},
			{"zzzzzzzzzzzzzzzz", false},
			{"", false},
		}

		for _, tt := range tests {
			id := ID(tt.id)
			if got := id.IsValid(); got != tt.expected {
				t.Errorf("%s.Valid = %v, want %v", tt.id, got, tt.expected)
			}
		}
	})
}

func TestReattachStealsAndBumpsEpoch(t *testing.T) {
	m := testManager()
	m.sessions["abc"] = &Session{ID: "abc", Container: &container.Container{ID: "x"}, Cmd: &exec.Cmd{}}

	// nil conns: stored, never invoked (invoking would nil-deref).
	// What matters here is steal mechanics + sink swap, not closing.
	var c1, c2 *websocket.Conn

	s, e1, prev, ok := m.Reattach("abc", c1)
	if !ok || s == nil || e1 != 1 || prev != nil {
		t.Fatalf("first Reattach = (%v, %d, %p, %v), want (sess, 1, nil, true)",
			s, e1, prev, ok)
	}

	s, e2, prev, ok := m.Reattach("abc", c2)
	if !ok || e2 != 2 || prev == nil {
		t.Fatalf("second Reattach = (%v, %d, %p, %v), want (sess, 2, non-nil, true)",
			s, e2, prev, ok)
	}
	// DO NOT invoke prev here: it closes c1, which is nil in this test.
	// Steal-closes-real-conn is covered by the handler flow, not unit-testable
	// without a live socket.
	s.sinkMu.Lock()
	sink := s.sink
	s.sinkMu.Unlock()
	if sink != c2 {
		t.Errorf("sink after steal = %p, want second conn %p", sink, c2)
	}
}

func TestDetachStaleEpochNoop(t *testing.T) {
	m := testManager()
	m.sessions["abc"] = &Session{ID: "abc", Container: &container.Container{ID: "x"}, Cmd: &exec.Cmd{}}

	if _, _, _, ok := m.Reattach("abc", nil); !ok {
		t.Fatal("Reattach failed")
	}
	if _, _, _, ok := m.Reattach("abc", nil); !ok {
		t.Fatal("Reattach failed")
	}
	// epoch is now 2: Detach with 1 must not mark detached.
	m.Detach("abc", 1)
	if m.sessions["abc"].detached {
		t.Error("stale-epoch Detach marked session detached")
	}
	m.Detach("abc", 2)
	if !m.sessions["abc"].detached {
		t.Error("current-epoch Detach did not mark session detached")
	}
}

func TestSweepExpiresGrace(t *testing.T) {
	m := testManager()
	m.sessions["abc"] = &Session{
		ID:         "abc",
		Container:  &container.Container{ID: "x"},
		detached:   true,
		detachedAt: time.Now().Add(-10 * time.Minute), // outside the resume window
	}
	m.sessions["fresh"] = &Session{
		ID:         "fresh",
		Container:  &container.Container{ID: "y"},
		detached:   true,
		detachedAt: time.Now(), // inside the resume window
	}

	m.sweepOnce(time.Now())

	if _, ok := m.sessions["abc"]; ok {
		t.Error("detached session outside the resume window was not cleared")
	}
	if _, ok := m.sessions["fresh"]; !ok {
		t.Error("detached session inside the resume window was cleared early")
	}
	// The cleared container returns to the pool: Get pops it without
	// touching docker (pool non-empty, no NewContainer call).
	got, err := m.pool.Get(container.DefaultSpec())
	if err != nil || got.ID != "x" {
		t.Errorf("Get after sweep = (%v, %v), want (x, nil)", got, err)
	}
}

func TestShellDiedStaleCmdNoop(t *testing.T) {
	m := testManager()
	cmdA, cmdB := &exec.Cmd{}, &exec.Cmd{}
	m.sessions["abc"] = &Session{ID: "abc", Container: &container.Container{ID: "x"}, Cmd: cmdA}

	m.ShellDied("abc", cmdB) // stale Wait from a previous shell generation
	if _, ok := m.sessions["abc"]; !ok {
		t.Fatal("stale ShellDied tore down a live session")
	}

	m.ShellDied("abc", cmdA)
	if _, ok := m.sessions["abc"]; ok {
		t.Error("current ShellDied did not tear down the session")
	}
	got, err := m.pool.Get(container.DefaultSpec())
	if err != nil || got.ID != "x" {
		t.Errorf("Get after ShellDied = (%v, %v), want recycled (x, nil)", got, err)
	}
}

func TestAbandonDestroysAndReports(t *testing.T) {
	m := testManager()

	if m.Abandon("missing") {
		t.Error("Abandon unknown token = true, want false")
	}

	// Discard shells out to docker but ignores errors: docker-free safe.
	m.sessions["abc"] = &Session{ID: "abc", Container: &container.Container{ID: "x"}}
	if !m.Abandon("abc") {
		t.Fatal("Abandon known session = false, want true")
	}
	if _, ok := m.sessions["abc"]; ok {
		t.Error("abandoned session record survives")
	}
}

func TestManagerScenario(t *testing.T) {
	m := NewManager(1)
	id := NewID()

	if _, ok := m.Scenario(id); ok {
		t.Error("unknown session must not report a scenario")
	}

	// no container needed: only the map entry matters
	m.sessions[id] = &Session{ID: id}
	m.SetScenario(id, "first-2")

	if got, ok := m.Scenario(id); !ok || got != "first-2" {
		t.Errorf("scenario = %q %t, want first-2 true", got, ok)
	}

	m.SetScenario(NewID(), "ignored") // unknown ids are a no-op
}

func TestCloseReasonUsesConfiguredLimits(t *testing.T) {
	t.Setenv("KE_SESSION_IDLE_TIMEOUT", "45m")
	t.Setenv("KE_SESSION_MAX_LIFETIME", "90m")
	env.Setup()
	t.Cleanup(env.Setup)

	if got, want := closeReason("idle"), "Session closed after 45 minutes of inactivity. Reload to start again."; got != want {
		t.Errorf("idle close reason = %q, want %q", got, want)
	}
	if got, want := closeReason("lifetime"), "Session reached its maximum lifetime of 1 hour 30 minutes. Reload to start again."; got != want {
		t.Errorf("lifetime close reason = %q, want %q", got, want)
	}
	if got, want := closeReason("other"), "Session ended. Reload to start again."; got != want {
		t.Errorf("other close reason = %q, want %q", got, want)
	}
}

func TestSweepExpiresIdleAndLongSessions(t *testing.T) {
	m := testManager()
	now := time.Now()

	idle := &Session{
		ID:        "idle",
		Container: &container.Container{ID: "idle"},
		createdAt: now.Add(-time.Hour),
	}
	idle.lastActive.Store(now.Add(-env.SessionIdleTimeout() - time.Minute).UnixNano())

	old := &Session{
		ID:        "old",
		Container: &container.Container{ID: "old"},
		createdAt: now.Add(-env.SessionMaxLifetime() - time.Minute),
	}
	old.lastActive.Store(now.UnixNano())

	fresh := &Session{
		ID:        "fresh",
		Container: &container.Container{ID: "fresh"},
		createdAt: now,
	}
	fresh.lastActive.Store(now.UnixNano())

	m.sessions["idle"] = idle
	m.sessions["old"] = old
	m.sessions["fresh"] = fresh

	m.sweepOnce(now)

	for _, id := range []ID{"idle", "old"} {
		if _, ok := m.sessions[id]; ok {
			t.Errorf("%s session was not cleared", id)
		}
	}
	if _, ok := m.sessions["fresh"]; !ok {
		t.Error("fresh session was cleared early")
	}
}

func TestTouchRefreshesIdleDeadline(t *testing.T) {
	now := time.Now()
	s := &Session{createdAt: now.Add(-time.Hour)}
	s.lastActive.Store(now.Add(-env.SessionIdleTimeout() - time.Minute).UnixNano())

	if !s.expired(now) {
		t.Fatal("idle session was not expired before input")
	}

	s.Touch()
	if s.expired(now) {
		t.Error("session was still expired after input")
	}
}

func TestExpiredReason(t *testing.T) {
	now := time.Now()

	idle := &Session{createdAt: now.Add(-time.Hour)}
	idle.lastActive.Store(now.Add(-env.SessionIdleTimeout() - time.Minute).UnixNano())
	if got := idle.expiredReason(now); got != "idle" {
		t.Errorf("idle reason = %q, want idle", got)
	}

	long := &Session{createdAt: now.Add(-env.SessionMaxLifetime() - time.Minute)}
	long.Touch()
	if got := long.expiredReason(now); got != "lifetime" {
		t.Errorf("long reason = %q, want lifetime", got)
	}

	fresh := &Session{createdAt: now}
	fresh.Touch()
	if got := fresh.expiredReason(now); got != "" {
		t.Errorf("fresh reason = %q, want empty", got)
	}
}

func TestStatus(t *testing.T) {
	m := testManager()
	now := time.Now()

	att := &Session{ID: "a1", Scenario: "first-1", createdAt: now.Add(-5 * time.Minute)}
	det := &Session{ID: "b2", Scenario: "docker-2", createdAt: now.Add(-3 * time.Minute), detached: true}

	att.Touch()
	m.sessions[att.ID] = att
	m.sessions[det.ID] = det

	status := m.Status()
	if status.Live != 2 || status.Attached != 1 || status.Detached != 1 {
		t.Fatalf("counts: live=%d attached=%d detached=%d, want 2/1/1", status.Live, status.Attached, status.Detached)
	}
	if len(status.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(status.Sessions))
	}

	states := map[string]SessionState{}
	for _, r := range status.Sessions {
		states[r.ID] = r
	}

	a, ok := states["a1"]
	if !ok {
		t.Fatal("a1 missing from status")
	}

	if !a.Attached || a.Scenario != "first-1" {
		t.Errorf("a1 = %+v, want attached first-1", a)
	}

	if a.AgeSeconds < 295 || a.AgeSeconds > 305 {
		t.Errorf("a1 age = %d, want ~300", a.AgeSeconds)
	}

	if a.IdleSeconds > 5 {
		t.Errorf("a1 idle = %d, want ~0 after Touch", a.IdleSeconds)
	}

	b, ok := states["b2"]
	if !ok {
		t.Fatal("b2 missing from status")
	}

	if b.Attached || b.Scenario != "docker-2" {
		t.Errorf("b2 = %+v, want detached docker-2", b)
	}

	if b.IdleSeconds < 175 || b.IdleSeconds > 185 {
		t.Errorf("b2 idle = %d, want ~180 (no input since creation)", b.IdleSeconds)
	}

	empty := testManager().Status()
	if empty.Live != 0 || empty.Sessions == nil || len(empty.Sessions) != 0 {
		t.Errorf("empty status = %+v, sessions must be an empty slice", empty)
	}
}
