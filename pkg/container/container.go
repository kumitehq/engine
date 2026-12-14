package container

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"github.com/kumitehq/engine/pkg/logger"
)

var log = logger.New("container")

// Spec is the sandbox a scenario runs in. Empty fields fall back to the
// default image and limits, so content only names what it needs.
type Spec struct {
	Image  string
	Memory string
	CPUs   string
}

// DefaultSpec is the default sandbox every task runs in.
func DefaultSpec() Spec {
	return Spec{Image: "kumite/base:latest", Memory: "64m", CPUs: ".25"}
}

// Equals reports whether two specs describe the same sandbox.
func Equals(a, b Spec) bool { return a.normalized() == b.normalized() }

func (s Spec) normalized() Spec {
	d := DefaultSpec()
	if s.Image == "" {
		s.Image = d.Image
	}
	if s.Memory == "" {
		s.Memory = d.Memory
	}
	if s.CPUs == "" {
		s.CPUs = d.CPUs
	}
	return s
}

// Container represents a running container in the pool.
type Container struct {
	ID   string
	Spec Spec
}

// NewContainer starts a locked-down container and returns it.
func NewContainer(spec Spec) (*Container, error) {
	spec = spec.normalized()
	var stdout bytes.Buffer

	cmd := exec.Command("docker", runArgs(spec)...)
	cmd.Stdout = &stdout

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker run: %w", err)
	}

	id := strings.TrimSpace(stdout.String())
	if len(id) < 12 {
		return nil, fmt.Errorf("docker run: unexpected container id %q", stdout.String())
	}

	return &Container{ID: id[:12], Spec: spec}, nil
}

// Rename renames the container. The name is cosmetic only, the ID is used to identify.
func (c *Container) Rename(name string) error {
	if _, err := exec.Command("docker", "rename", c.ID, name).CombinedOutput(); err == nil {
		return nil
	}

	// docker rejects a rename to the current name, which means success.
	if cur, err := exec.Command("docker", "inspect", "-f", "{{.Name}}", c.ID).Output(); err == nil {
		if matches(string(cur), name) {
			return nil
		}
	}

	// A stale container from an earlier run still holds the name: drop it first.
	exec.Command("docker", "rm", "-f", name).Run()
	if out, err := exec.Command("docker", "rename", c.ID, name).CombinedOutput(); err != nil {
		return fmt.Errorf("docker rename: %w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}

// Exec returns a docker exec command for this container. -t is required
// because stdin is the PTY tty end; against plain pipes it kills the shell.
// env becomes -e flags because docker does not forward host env.
func (c *Container) Exec(env []string, args ...string) *exec.Cmd {
	parts := []string{"exec", "-i", "-t"}
	for _, e := range env {
		parts = append(parts, "-e", e)
	}
	parts = append(parts, c.ID)
	parts = append(parts, args...)
	return exec.Command("docker", parts...)
}

// ExecNoninteractive execs a command without an interactive shell. -i lets
// callers pipe fixture data in; a nil stdin still behaves like /dev/null.
func (c *Container) ExecNoninteractive(args ...string) *exec.Cmd {
	parts := []string{"exec", "-i"}
	parts = append(parts, c.ID)
	parts = append(parts, args...)
	return exec.Command("docker", parts...)
}

// Reset clears the writable state a recycled container may still hold
// (i.e. everything in /tmp)
func (c *Container) Reset() error {
	cmd := "find /tmp -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +"
	out, err := c.ExecNoninteractive("sh", "-c", cmd).CombinedOutput()
	if err != nil {
		return fmt.Errorf("reset /tmp: %w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}

// Kill terminates and removes the container.
func (c *Container) Kill() error {
	exec.Command("docker", "kill", c.ID).Run()
	exec.Command("docker", "rm", "-f", c.ID).Run()
	return nil
}

// runArgs returns the default container policy and merges spec values.
func runArgs(spec Spec) []string {
	spec = spec.normalized()
	return []string{
		"run", "-d",
		"--read-only",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--tmpfs", "/workspace:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=755,size=64m",
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=1777,size=64m",
		"-u", "1001:1001",
		"--memory=" + spec.Memory,
		"--cpus=" + spec.CPUs,
		"--pids-limit=128",
		"--ulimit", "cpu=300",
		"--network=none",
		"-e", "TERM=xterm",
		"-e", "HOME=/tmp",
		spec.Image, "sleep", "infinity",
	}
}

func matches(a, b string) bool {
	return strings.TrimPrefix(strings.TrimSpace(a), "/") == b
}
