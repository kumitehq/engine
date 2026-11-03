//go:build docker

package scenario

import (
	"testing"

	"github.com/tjblackheart/kumite-engine/pkg/container"
)

// Docker-backed tests for the seeding path: they prove the pieces unit
// tests cannot (exec stdin piping, the wipe, setup execution). Run with:
//
//	go test -tags docker ./pkg/scenario/
//
// Requires the kumite/base:latest image (just base_image).

func dockerExec(t *testing.T, c *container.Container, args ...string) (string, error) {
	t.Helper()
	out, err := c.ExecNoninteractive(args...).CombinedOutput()
	return string(out), err
}

func mustExec(t *testing.T, c *container.Container, args ...string) string {
	t.Helper()
	out, err := dockerExec(t, c, args...)
	if err != nil {
		t.Fatalf("exec %v: %v: %s", args, err, out)
	}
	return out
}

func newTestContainer(t *testing.T) *container.Container {
	t.Helper()
	c, err := container.NewContainer(container.DefaultSpec())
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	t.Cleanup(func() { _ = c.Kill() })
	return c
}

func TestApplyWritesFixturesAndWipes(t *testing.T) {
	c := newTestContainer(t)

	// Stale state from a "previous session": Apply must remove it.
	mustExec(t, c, "sh", "-c", "echo stale > /workspace/stale.txt")

	s := Scenario{
		ID: "linux-x",
		Files: []File{
			{Path: "/workspace/hello.txt", Content: "hi"},
			{Path: "/workspace/notes/deep.txt", Content: "deep"},
		},
		Setup: []string{"echo made > $WORKSPACE/setup.txt"},
	}
	if err := s.Apply(c, "ns-test"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := mustExec(t, c, "cat", "/workspace/hello.txt"); got != "hi" {
		t.Errorf("hello.txt = %q, want %q", got, "hi")
	}
	if got := mustExec(t, c, "cat", "/workspace/notes/deep.txt"); got != "deep" {
		t.Errorf("nested file = %q, want %q (parents must be created)", got, "deep")
	}
	if got := mustExec(t, c, "cat", "/workspace/setup.txt"); got != "made\n" {
		t.Errorf("setup.txt = %q, want %q", got, "made\n")
	}
	if _, err := dockerExec(t, c, "test", "-e", "/workspace/stale.txt"); err == nil {
		t.Error("stale.txt survived the default wipe")
	}
}

func TestApplyResetFalsePreservesState(t *testing.T) {
	c := newTestContainer(t)

	mustExec(t, c, "sh", "-c", "echo keep > /workspace/keep.txt")

	no := false
	s := Scenario{
		ID:    "linux-y",
		Reset: &no,
		Files: []File{{Path: "/workspace/extra.txt", Content: "extra"}},
	}
	if err := s.Apply(c, "ns-test"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := mustExec(t, c, "cat", "/workspace/keep.txt"); got != "keep\n" {
		t.Errorf("keep.txt = %q, want %q (reset:false must preserve)", got, "keep\n")
	}
	if got := mustExec(t, c, "cat", "/workspace/extra.txt"); got != "extra" {
		t.Errorf("extra.txt = %q, want %q", got, "extra")
	}
}

func TestApplyExpandsSessionID(t *testing.T) {
	c := newTestContainer(t)

	s := Scenario{
		ID:    "k8s-x",
		Setup: []string{"echo ns=$SESSION_ID > /workspace/ns.txt"},
	}
	if err := s.Apply(c, "abc123"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := mustExec(t, c, "cat", "/workspace/ns.txt"); got != "ns=abc123\n" {
		t.Errorf("ns.txt = %q, want %q", got, "ns=abc123\n")
	}
}

func TestValidateSolutionOnSeededContainer(t *testing.T) {
	c := newTestContainer(t)

	s := Scenario{
		ID:    "linux-1",
		Files: []File{{Path: "/workspace/me.txt", Content: "kumite"}},
		Checks: []Check{
			{Run: []string{"cat", "/workspace/me.txt"}, Equals: "kumite"},
		},
	}
	if err := s.Apply(c, ""); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if !s.ValidateSolution(c) {
		t.Error("ValidateSolution = false on a seeded container, want true")
	}

	// Break the end-state and it must flip: proves the probe actually ran.
	mustExec(t, c, "sh", "-c", "echo wrong > /workspace/me.txt")
	if s.ValidateSolution(c) {
		t.Error("ValidateSolution = true on a broken container, want false")
	}

	// stderr noise must not be mistaken for a passing value.
	noisy := Scenario{ID: "noisy", Checks: []Check{{Run: []string{"sh", "-c", "echo out; echo err >&2"}, Equals: "out\n"}}}
	if noisy.ValidateSolution(c) {
		t.Error("ValidateSolution = true when stderr polluted the output, want false")
	}
}

func TestApplyWritesCwdMarker(t *testing.T) {
	c := newTestContainer(t)

	withCwd := Scenario{
		ID:    "with-cwd",
		Cwd:   workspaceDir + "/app",
		Setup: []string{"mkdir -p $WORKSPACE/app"},
	}
	if err := withCwd.Apply(c, "s1"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := mustExec(t, c, "cat", cwdMarker); got != workspaceDir+"/app\n" {
		t.Errorf("cwd marker = %q", got)
	}

	// The marker is one-shot for the shell, but seeding must always rewrite it.
	plain := Scenario{ID: "plain"}
	if err := plain.Apply(c, "s2"); err != nil {
		t.Fatalf("apply plain: %v", err)
	}
	if got := mustExec(t, c, "cat", cwdMarker); got != workspaceDir+"\n" {
		t.Errorf("default cwd marker = %q", got)
	}
}
