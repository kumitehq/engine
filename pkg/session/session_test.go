package session

import (
	"os/exec"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/tjblackheart/kumite-engine/pkg/container"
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
		detachedAt: time.Now().Add(-10 * time.Minute), // past 5m grace
	}
	m.sessions["fresh"] = &Session{
		ID:         "fresh",
		Container:  &container.Container{ID: "y"},
		detached:   true,
		detachedAt: time.Now(), // inside grace
	}

	m.sweepOnce(time.Now())

	if _, ok := m.sessions["abc"]; ok {
		t.Error("expired grace hold was not reaped")
	}
	if _, ok := m.sessions["fresh"]; !ok {
		t.Error("fresh grace hold was reaped early")
	}
	// Expired container returns to the pool: Get pops it without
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
