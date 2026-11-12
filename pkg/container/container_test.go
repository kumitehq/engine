package container

import (
	"slices"
	"testing"
)

func TestRunArgsDefaults(t *testing.T) {
	args := runArgs(Spec{})

	for _, want := range []string{
		"--memory=64m",
		"--cpus=.25",
		"--network=none",
		"--read-only",
		"--ulimit",
		"cpu=300",
		"/workspace:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=755,size=64m",
		"/tmp:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=1777,size=64m",
		"HOME=/tmp",
		"kumite/base:latest",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("default args missing %q: %v", want, args)
		}
	}
}

func TestRunArgsOverrides(t *testing.T) {
	args := runArgs(Spec{Image: "kumite/devops:1", Memory: "256m", CPUs: "0.5"})

	for _, want := range []string{
		"--memory=256m",
		"--cpus=0.5",
		"--network=none",
		"kumite/devops:1",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("override args missing %q: %v", want, args)
		}
	}
}
