package scenario

import (
	"path/filepath"
	"testing"
)

func TestValidateScenarioPaths(t *testing.T) {
	tests := []struct {
		name    string
		files   []File
		setup   []string
		wantErr bool
	}{
		{
			name:  "valid plain and nested paths",
			files: []File{{Path: "/workspace/a.txt"}, {Path: "/workspace/notes/deep/b.txt"}},
		},
		{
			name:    "empty path",
			files:   []File{{Path: ""}},
			wantErr: true,
		},
		{
			name:    "relative path",
			files:   []File{{Path: "a.txt"}},
			wantErr: true,
		},
		{
			name:    "outside the writable root",
			files:   []File{{Path: "/etc/passwd"}},
			wantErr: true,
		},
		{
			name:    "traversal escapes the root",
			files:   []File{{Path: "/workspace/../etc/passwd"}},
			wantErr: true,
		},
		{
			name:    "root itself is not a file",
			files:   []File{{Path: "/workspace"}},
			wantErr: true,
		},
		{
			name:    "duplicate path",
			files:   []File{{Path: "/workspace/a.txt"}, {Path: "/workspace/a.txt"}},
			wantErr: true,
		},
		{
			name:    "empty setup command",
			setup:   []string{"echo ok", ""},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// every scenario carries a check; these cases are about paths
			s := Scenario{ID: "x", Files: tt.files, Setup: tt.setup, Checks: []Check{{Run: []string{"ls"}}}}
			err := validateScenario(s)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateScenario() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestScenarioRequiresChecks(t *testing.T) {
	s := Scenario{ID: "x", Files: []File{{Path: "/workspace/a.txt"}}, Setup: []string{"echo ok"}}
	if err := validateScenario(s); err == nil {
		t.Error("validateScenario with no checks: got nil, want error")
	}

	s.Checks = []Check{{Run: []string{"ls"}}}
	if err := validateScenario(s); err != nil {
		t.Errorf("validateScenario with a check: %v, want nil", err)
	}
}

func TestShouldResetDefaultsToTrue(t *testing.T) {
	yes, no := true, false

	tests := []struct {
		name string
		set  *bool
		want bool
	}{
		{name: "absent wipes", set: nil, want: true},
		{name: "explicit true wipes", set: &yes, want: true},
		{name: "explicit false preserves", set: &no, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Scenario{Reset: tt.set}
			if got := s.ShouldReset(); got != tt.want {
				t.Errorf("ShouldReset() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExpandFixtureVars(t *testing.T) {
	vars := map[string]string{"WORKSPACE": "/workspace", "SESSION_ID": "abc123"}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "bare session id", in: "kubectl -n $SESSION_ID apply -f x", want: "kubectl -n abc123 apply -f x"},
		{name: "braced workspace", in: "cd ${WORKSPACE} && ls", want: "cd /workspace && ls"},
		{name: "no vars untouched", in: "echo hello", want: "echo hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := expand(tt.in, vars); got != tt.want {
				t.Errorf("expand(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestLoadParsesFixtures(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: "Broken deploy"
  order: 1
  checks: [{run: [ls]}]
  files:
    - path: /workspace/broken.yaml
      content: |
        apiVersion: v1
        kind: Pod
  setup:
    - "kubectl -n $SESSION_ID apply -f $WORKSPACE/broken.yaml"
  reset: false
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	got, err := s.Get("linux-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "/workspace/broken.yaml" {
		t.Errorf("Files = %+v, want one /workspace/broken.yaml", got.Files)
	}
	if len(got.Setup) != 1 {
		t.Errorf("Setup = %v, want one command", got.Setup)
	}
	if got.ShouldReset() {
		t.Error("ShouldReset() = true, want false (reset: false)")
	}
}

func TestLoadRejectsBadFixturePaths(t *testing.T) {
	for _, path := range []string{"relative.txt", "/etc/passwd", "/workspace/../etc/passwd"} {
		t.Run(path, func(t *testing.T) {
			root := t.TempDir()
			writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
x:
  title: A
  order: 1
  checks: [{run: [ls]}]
  files:
    - path: `+path+`
      content: "boom"
`)
			if _, err := Load(root); err == nil {
				t.Errorf("Load with fixture path %q: got nil error, want error", path)
			}
		})
	}
}

func TestLoadRejectsScenarioWithoutChecks(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
x:
  title: A
  order: 1
`)

	if _, err := Load(root); err == nil {
		t.Error("Load with no checks: got nil error, want error (a scenario must be gradable)")
	}
}

func TestValidateScenarioRejectsPaddedEquals(t *testing.T) {
	s := Scenario{
		ID:     "padded",
		Checks: []Check{{Run: []string{"true"}, Equals: "value\n"}},
	}
	if err := validateScenario(s); err == nil {
		t.Error("trailing whitespace in equals must fail validation")
	}
}
