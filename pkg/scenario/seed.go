package scenario

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tjblackheart/kumite-engine/pkg/container"
)

const (
	workspaceDir = "/workspace"     // the one writable tmpfs
	applyTimeout = 30 * time.Second // cap a wedged docker exec
)

// fixtureRoots: the root FS is read-only, so reject other paths at load.
var fixtureRoots = []string{workspaceDir}

// cwdMarker is a one-shot hint for the live shell: where the next prompt
// should stand. See the PROMPT_COMMAND in the base image.
const cwdMarker = workspaceDir + "/.kumite-cwd"

// ShouldReset defaults to true: a pooled container must not leak files.
func (s Scenario) ShouldReset() bool {
	return s.Reset == nil || *s.Reset
}

// ShouldShowReference defaults to true, so a solved drill can teach one route
// through it. Graded content opts out with show_reference: false.
func (s Scenario) ShouldShowReference() bool {
	return s.ShowReference == nil || *s.ShowReference
}

// Apply wipes and seeds the container. reset: false keeps existing files.
// sessionID fills $SESSION_ID for setup commands.
func (s Scenario) Apply(c *container.Container, sessionID string) error {
	if c == nil {
		return fmt.Errorf("seed %q: nil container", s.ID)
	}

	reset := s.ShouldReset()
	log.Debug("seed", "id", s.ID, "reset", reset, "files", len(s.Files), "setups", len(s.Setup))

	if reset {
		cmd := c.ExecNoninteractive("find", workspaceDir, "-mindepth", "1", "-depth", "-delete")
		if _, err := run(cmd, nil); err != nil {
			return fmt.Errorf("seed %q: wipe %s: %w", s.ID, workspaceDir, err)
		}
	}

	vars := map[string]string{
		"WORKSPACE":  workspaceDir,
		"SESSION_ID": sessionID,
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

	// The shell outlives a scenario, so it needs to be told where to stand.
	// PROMPT_COMMAND in the session shell reads this once and removes it.
	target := s.Cwd
	if target == "" {
		target = workspaceDir
	}
	cmd := c.ExecNoninteractive("sh", "-c", `cat > "$1"`, "sh", cwdMarker)
	if _, err := run(cmd, strings.NewReader(target+"\n")); err != nil {
		return fmt.Errorf("seed %q: write cwd marker: %w", s.ID, err)
	}

	log.Debugf("seed %s: done", s.ID)

	return nil
}

// validateScenario fails load on content mistakes: no checks, bad fixture paths.
func validateScenario(s Scenario) error {
	if len(s.Checks) == 0 {
		return fmt.Errorf("scenario %q: no checks: a scenario must be gradable", s.ID)
	}
	for _, check := range s.Checks {
		if check.Equals != "" && strings.TrimSpace(check.Equals) != check.Equals {
			return fmt.Errorf("scenario %q: check equals has surrounding whitespace; use |- for multiline values", s.ID)
		}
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

	for _, l := range s.Links {
		if strings.TrimSpace(l.Label) == "" {
			return fmt.Errorf("scenario %q: link with empty label", s.ID)
		}
		u, err := url.Parse(l.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("scenario %q: link %q must be a https URL", s.ID, l.URL)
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

// expand substitutes the fixture allowlist; exec has no shell of its own.
func expand(s string, vars map[string]string) string {
	for k, v := range vars {
		s = strings.ReplaceAll(s, "${"+k+"}", v)
		s = strings.ReplaceAll(s, "$"+k, v)
	}
	return s
}

// run execs cmd under a hard timeout and returns combined output.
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
