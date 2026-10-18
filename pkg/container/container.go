package container

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Container represents a running container in the pool.
type Container struct {
	ID string
}

// NewContainer creates a detached container with security constraints
// and returns it.
func NewContainer(sessionID string) (*Container, error) {
	var stdout bytes.Buffer

	cmd := exec.Command(
		"docker", "run", "-d",
		"--name", "tp-user-"+sessionID,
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
		"tpg/base:latest", "sleep", "infinity",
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

// Rename renames the container (cosmetic: keeps `docker ps` mapped to the
// current session). Failures are the caller's decision — the struct ID,
// not the name, drives Exec/Kill.
func (c *Container) Rename(name string) error {
	if out, err := exec.Command("docker", "rename", c.ID, name).CombinedOutput(); err != nil {
		return fmt.Errorf("docker rename: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Exec returns a command that execs into this container.
// Keep -t: stdin is a real TTY (the PTY tty end), so the container side
// gets line discipline. -t against plain pipes kills the shell instantly.
// env adds -e KEY=VAL flags (docker CLI does not forward host env).
func (c *Container) Exec(env []string, args ...string) *exec.Cmd {
	parts := []string{"exec", "-i", "-t"}
	for _, e := range env {
		parts = append(parts, "-e", e)
	}
	parts = append(parts, c.ID)
	parts = append(parts, args...)
	return exec.Command("docker", parts...)
}

// ExecNoninteractive execs a command without an interactive shell.
// Use it to call the validations.
//
// -i attaches stdin so callers can pipe data in (fixture files). A nil
// cmd.Stdin is /dev/null, i.e. immediate EOF, so probes that never read
// stdin behave exactly as before.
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
