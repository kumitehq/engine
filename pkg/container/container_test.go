package container

import (
	"slices"
	"strings"
	"testing"
)

func TestMatches(t *testing.T) {
	tests := []struct {
		current string
		want    string
		ok      bool
	}{
		{"/kumite-user-abc", "kumite-user-abc", true},
		{"kumite-user-abc", "kumite-user-abc", true},
		{" /kumite-user-abc ", "kumite-user-abc", true},
		{"/kumite-user-other", "kumite-user-abc", false},
		{"", "kumite-user-abc", false},
	}
	for _, tc := range tests {
		if got := matches(tc.current, tc.want); got != tc.ok {
			t.Errorf("matches(%q, %q) = %v, want %v", tc.current, tc.want, got, tc.ok)
		}
	}
}

func TestRunArgsDefaults(t *testing.T) {
	args := runArgs(Spec{})

	for _, want := range []string{
		"--memory=64m",
		"--cpus=.25",
		"--network=none",
		"--read-only",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--pids-limit=128",
		"--ulimit",
		"cpu=300",
		"1001:1001",
		"/workspace:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=755,size=64m",
		"/tmp:rw,exec,nosuid,nodev,uid=1001,gid=1001,mode=1777,size=64m",
		"HOME=/tmp",
		"kumite/base:latest",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("default args missing %q: %v", want, args)
		}
	}

	for _, arg := range args {
		if strings.Contains(arg, "docker.sock") || arg == "-v" || strings.HasPrefix(arg, "--volume") {
			t.Errorf("session container got a host mount: %q", arg)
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

func TestEquals(t *testing.T) {
	tests := []struct {
		name string
		a, b Spec
		want bool
	}{
		{"empty equals default", Spec{}, DefaultSpec(), true},
		{"both empty", Spec{}, Spec{}, true},
		{"same override", Spec{Image: "kumite/devops:1", Memory: "256m", CPUs: ".5"}, Spec{Image: "kumite/devops:1", Memory: "256m", CPUs: ".5"}, true},
		{"differing image", Spec{}, Spec{Image: "kumite/devops:1"}, false},
		{"differing memory", DefaultSpec(), Spec{Memory: "256m"}, false},
		{"image only, defaults elsewhere", Spec{Image: "kumite/devops:1"}, Spec{Image: "kumite/devops:1", Memory: "64m", CPUs: ".25"}, true},
	}
	for _, tt := range tests {
		if got := Equals(tt.a, tt.b); got != tt.want {
			t.Errorf("%s: Equals(%+v, %+v) = %v, want %v", tt.name, tt.a, tt.b, got, tt.want)
		}
	}
}
