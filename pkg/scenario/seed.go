package scenario

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tjblackheart/tpg/pkg/container"
)

const (
	// workspaceDir is the one writable tmpfs in the container: the seed
	// target, and the $WORKSPACE value expanded in setup commands.
	workspaceDir = "/workspace"
	// applyTimeout bounds each fixture step so a wedged docker exec cannot
	// hang the websocket handshake.
	applyTimeout = 30 * time.Second
)

// fixtureRoots are the only directories fixtures may write into. The
// container root FS is read-only, so anything else would fail at runtime;
// failing at load instead keeps content mistakes loud.
var fixtureRoots = []string{workspaceDir}

// ShouldReset reports whether a fresh connect must wipe /workspace before
// applying fixtures. The field defaults to true when absent: a container
// pulled from the pool must never leak a previous session's files.
func (s Scenario) ShouldReset() bool {
	return s.Reset == nil || *s.Reset
}

// Apply prepares a freshly created container for this scenario: wipe
// /workspace (unless reset: false), write files:, then run setup:. It runs
// once per fresh connect, before the shell starts.
//
// Docker knowledge stays in the container package; this is the seeding twin
// of ValidateSolution: the scenario drives the container, not the reverse.
// sessionNS feeds $SESSION_NS (the k8s namespace convention, ns = session).
func (s Scenario) Apply(c *container.Container, sessionNS string) error {
	if c == nil {
		return fmt.Errorf("seed %q: nil container", s.ID)
	}

	reset := s.ShouldReset()
	log.Debugf("seed %s: reset=%t files=%d setup=%d", s.ID, reset, len(s.Files), len(s.Setup))

	if reset {
		cmd := c.ExecNoninteractive("find", workspaceDir, "-mindepth", "1", "-depth", "-delete")
		if _, err := run(cmd, nil); err != nil {
			return fmt.Errorf("seed %q: wipe %s: %w", s.ID, workspaceDir, err)
		}
	}

	vars := map[string]string{
		"WORKSPACE":  workspaceDir,
		"SESSION_NS": sessionNS,
	}

	for _, f := range s.Files {
		log.Debugf("seed %s: write %s (%d bytes)", s.ID, f.Path, len(f.Content))

		// $1 carries the path, so the script never interpolates it: a
		// hostile filename cannot turn into a command.
		cmd := c.ExecNoninteractive("sh", "-c", `mkdir -p "$(dirname "$1")" && cat > "$1"`, "sh", f.Path)
		if _, err := run(cmd, strings.NewReader(f.Content)); err != nil {
			return fmt.Errorf("seed %q: write %s: %w", s.ID, f.Path, err)
		}
	}

	for _, step := range s.Setup {
		cmdline := expand(step, vars)
		log.Debugf("seed %s: setup %q", s.ID, cmdline)

		cmd := c.ExecNoninteractive("sh", "-c", cmdline)
		if _, err := run(cmd, nil); err != nil {
			return fmt.Errorf("seed %q: setup %q: %w", s.ID, step, err)
		}
	}

	log.Debugf("seed %s: done", s.ID)

	return nil
}

// validateScenario rejects scenario mistakes at load: all errors here must fail
// startup, not ship silently. A scenario must be gradable (at least one check),
// and its fixture paths are confined to the writable roots.
func validateScenario(s Scenario) error {
	if len(s.Checks) == 0 {
		return fmt.Errorf("scenario %q: no checks: a drill must be gradable", s.ID)
	}

	seen := make(map[string]struct{}, len(s.Files))

	for _, f := range s.Files {
		if f.Path == "" {
			return fmt.Errorf("scenario %q: file with empty path", s.ID)
		}
		if !filepath.IsAbs(f.Path) {
			return fmt.Errorf("scenario %q: file path %q must be absolute", s.ID, f.Path)
		}
		if p := filepath.Clean(f.Path); p != f.Path {
			return fmt.Errorf("scenario %q: file path %q is not clean (want %q)", s.ID, f.Path, p)
		}
		if !underRoot(f.Path) {
			return fmt.Errorf("scenario %q: file path %q outside %v", s.ID, f.Path, fixtureRoots)
		}
		if _, dup := seen[f.Path]; dup {
			return fmt.Errorf("scenario %q: duplicate file path %q", s.ID, f.Path)
		}
		seen[f.Path] = struct{}{}
	}

	for _, step := range s.Setup {
		if strings.TrimSpace(step) == "" {
			return fmt.Errorf("scenario %q: empty setup command", s.ID)
		}
	}

	return nil
}

// underRoot reports whether p lives below one of the fixture roots.
func underRoot(p string) bool {
	for _, root := range fixtureRoots {
		if strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	return false
}

// expand substitutes the fixture variable allowlist. exec has no shell of
// its own, so an unprefixed $VAR would never reach the command otherwise.
func expand(s string, vars map[string]string) string {
	for k, v := range vars {
		s = strings.ReplaceAll(s, "${"+k+"}", v)
		s = strings.ReplaceAll(s, "$"+k, v)
	}
	return s
}

// run starts cmd with optional stdin under a hard timeout and returns the
// combined output. A nil stdin is /dev/null (immediate EOF), which is what
// the wipe and setup steps want.
func run(cmd *exec.Cmd, stdin io.Reader) ([]byte, error) {
	var buf bytes.Buffer
	cmd.Stdin = stdin
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	timer := time.AfterFunc(applyTimeout, func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	err := cmd.Wait()
	timer.Stop()

	if err != nil {
		if out := strings.TrimSpace(buf.String()); out != "" {
			return buf.Bytes(), fmt.Errorf("%w: %s", err, out)
		}
		return buf.Bytes(), err
	}

	return buf.Bytes(), nil
}
