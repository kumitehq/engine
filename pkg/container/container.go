package container

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"github.com/tjblackheart/kumite-engine/pkg/logger"
)

var log = logger.New("container")

// Container represents a running container in the pool.
type Container struct{ ID string }

// NewContainer starts a locked-down container and returns it.
func NewContainer() (*Container, error) {
	var stdout bytes.Buffer

	cmd := exec.Command(
		"docker", "run", "-d",
		"--read-only",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--tmpfs", "/workspace:rw,exec,uid=1001,gid=1001,mode=755",
		"-u", "1001:1001",
		"--memory=64m",
		"--cpus=.25",
		"--pids-limit=128",
		"--network=none",
		"-e", "TERM=xterm",
		"kumite/base:latest", "sleep", "infinity",
	)
	cmd.Stdout = &stdout

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker run: %w", err)
	}

	id := strings.TrimSpace(stdout.String())
	if len(id) < 12 {
		return nil, fmt.Errorf("docker run: unexpected container id %q", stdout.String())
	}

	return &Container{ID: id[:12]}, nil
}

// Rename renames the container. The name is cosmetic only, the ID is used to identify.
func (c *Container) Rename(name string) error {
	out, err := exec.Command("docker", "rename", c.ID, name).CombinedOutput()
	if err == nil {
		return nil
	}

	// A container from an earlier engine run can still hold this name: the
	// session token is the identity, so a leftover with the same name is stale.
	// Drop it and claim the name again.
	exec.Command("docker", "rm", "-f", name).Run()
	if out, err = exec.Command("docker", "rename", c.ID, name).CombinedOutput(); err != nil {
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

// Kill terminates and removes the container.
func (c *Container) Kill() error {
	exec.Command("docker", "kill", c.ID).Run()
	exec.Command("docker", "rm", "-f", c.ID).Run()
	return nil
}
