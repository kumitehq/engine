package scenario

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeYAML(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadNestedLayout(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "b.yaml", `
linux-second:
  title: "Second"
  instructions: "do b"
  order: 2
  checks: [{run: [ls]}]
linux-first:
  title: "First"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "free"), "a.yaml", `
docker-run:
  title: "Run"
  instructions: "do c"
  order: 1
  checks: [{run: [ls]}]
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s) != 3 {
		t.Fatalf("loaded %d scenarios, want 3", len(s))
	}

	// path + collection derived from location, never typed
	for _, sc := range s {
		wantPath := map[string]string{"linux-first": "linux", "linux-second": "linux", "docker-run": "docker"}[sc.ID]
		if sc.Path != wantPath {
			t.Errorf("%s path = %q, want %q", sc.ID, sc.Path, wantPath)
		}
		if sc.Collection != "free" {
			t.Errorf("%s collection = %q, want free", sc.ID, sc.Collection)
		}
	}

	// Get hit + miss
	got, err := s.Get("linux-first")
	if err != nil || got.Title != "First" {
		t.Errorf("Get(linux-first) = (%v, %v), want First", got, err)
	}
	if _, err := s.Get("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(nope) = %v, want ErrNotFound", err)
	}

	// ByPath ordering: file order is second,first; the order field wins.
	linux := s.ByPath("linux")
	if len(linux) != 2 || linux[0].ID != "linux-first" || linux[1].ID != "linux-second" {
		t.Errorf("ByPath(linux) = %v, want [linux-first linux-second]", linux)
	}

	// Task strips answers but keeps navigation context
	task := got.Task()
	if task.ID != "linux-first" || task.Path != "linux" || task.Order != 1 {
		t.Errorf("Task() = %+v, want id/path/order carried", task)
	}
}

func TestLoadCollectionFromLocation(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "core"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")
	writeYAML(t, filepath.Join(root, "linux", "extra"), "b.yaml", "y:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	collections := map[string]string{}
	for _, sc := range s {
		collections[sc.ID] = sc.Collection
	}
	if collections["x"] != "core" || collections["y"] != "extra" {
		t.Errorf("collections = %v, want x=core y=extra", collections)
	}
}

func TestLoadOpaqueCollection(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "anything"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load with opaque collection: %v", err)
	}
	if len(s) != 1 || s[0].Collection != "anything" {
		t.Errorf("loaded %+v, want one scenario in collection anything", s)
	}
}

func TestLoadMissingCollectionLevel(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux"), "a.yaml", "x:\n  title: A\n  order: 1\n")

	if _, err := Load(root); err == nil {
		t.Error("Load with scenario outside path/collection dirs: got nil error, want error")
	}
}

func TestLoadDuplicateID(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "dup:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")
	writeYAML(t, filepath.Join(root, "docker", "free"), "b.yaml", "dup:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(root); err == nil {
		t.Error("Load with duplicate id across paths: got nil error, want error")
	}
}

func TestLoadDuplicateOrder(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\ny:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(root); err == nil {
		t.Error("Load with duplicate order in track: got nil error, want error")
	}

	// same order in different paths is fine
	root2 := t.TempDir()
	writeYAML(t, filepath.Join(root2, "linux", "free"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")
	writeYAML(t, filepath.Join(root2, "docker", "free"), "b.yaml", "y:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(root2); err != nil {
		t.Errorf("Load with same order across paths: %v, want nil", err)
	}

	// same order in different collections of one path is fine (separate tracks)
	root3 := t.TempDir()
	writeYAML(t, filepath.Join(root3, "linux", "free"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")
	writeYAML(t, filepath.Join(root3, "linux", "pro"), "b.yaml", "y:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(root3); err != nil {
		t.Errorf("Load with same order across collections: %v, want nil", err)
	}
}

func TestLoadMultipleRoots(t *testing.T) {
	first := t.TempDir()
	writeYAML(t, filepath.Join(first, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	second := t.TempDir()
	writeYAML(t, filepath.Join(second, "docker", "free"), "b.yaml", "b:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(first, second)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s) != 2 {
		t.Fatalf("loaded %d scenarios, want 2", len(s))
	}
	for _, id := range []string{"a", "b"} {
		if _, err := s.Get(id); err != nil {
			t.Errorf("Get(%q): %v", id, err)
		}
	}
}

func TestLoadDuplicateAcrossRoots(t *testing.T) {
	first := t.TempDir()
	writeYAML(t, filepath.Join(first, "linux", "free"), "a.yaml", "dup:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	second := t.TempDir()
	writeYAML(t, filepath.Join(second, "docker", "free"), "b.yaml", "dup:\n  title: B\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(first, second); err == nil || !strings.Contains(err.Error(), "duplicate scenario id") {
		t.Errorf("Load duplicate across roots = %v, want duplicate id error", err)
	}
}

func TestLoadSkipsMissingRoot(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root, filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("Load with a missing extra root: %v", err)
	}
	if len(s) != 1 {
		t.Errorf("loaded %d scenarios, want 1", len(s))
	}

	s, err = Load(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("Load(missing): %v", err)
	}
	if len(s) != 0 {
		t.Errorf("Load(missing) = %d scenarios, want 0", len(s))
	}
}

func TestLoadTrackMetaStaysPerRoot(t *testing.T) {
	first := t.TempDir()
	writeYAML(t, filepath.Join(first, "linux", "free"), "_meta.yaml", "name: First\n")
	writeYAML(t, filepath.Join(first, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	second := t.TempDir()
	writeYAML(t, filepath.Join(second, "linux", "free"), "_meta.yaml", "name: Second\n")
	writeYAML(t, filepath.Join(second, "linux", "free"), "b.yaml", "b:\n  title: B\n  order: 2\n  checks: [{run: [ls]}]\n")

	s, err := Load(first, second)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, tc := range []struct{ id, name string }{{"a", "First"}, {"b", "Second"}} {
		sc, err := s.Get(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if sc.TrackName != tc.name {
			t.Errorf("%s track = %q, want %q", tc.id, sc.TrackName, tc.name)
		}
	}
}

func TestLoadRepeatable(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "x:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	if _, err := Load(root); err != nil {
		t.Fatalf("first Load: %v", err)
	}
	// global lookup reset: second load must not see ghosts or false dupes
	s, err := Load(root)
	if err != nil {
		t.Fatalf("second Load: %v", err)
	}
	if _, err := s.Get("x"); err != nil {
		t.Errorf("Get after reload: %v", err)
	}
}

func TestNextInPath(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: One
  order: 1
  checks: [{run: [ls]}]
linux-2:
  title: Two
  order: 2
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "basics"), "b.yaml", `
docker-b1:
  title: Basics One
  order: 1
  checks: [{run: [ls]}]
docker-b2:
  title: Basics Two
  order: 2
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "compose"), "c.yaml", `
docker-c1:
  title: Compose One
  order: 1
  checks: [{run: [ls]}]
docker-c2:
  title: Compose Two
  order: 2
  checks: [{run: [ls]}]
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	next := s.NextInPath("linux-1")
	if next == nil || next.ID != "linux-2" {
		t.Errorf("NextInPath(linux-1) = %v, want linux-2", next)
	}

	// end of track: no next, and tracks never cross into docker
	if next := s.NextInPath("linux-2"); next != nil {
		t.Errorf("NextInPath(linux-2) = %v, want nil (end of track)", next.ID)
	}

	// docker/basics and docker/compose share a path but are separate tracks
	if next := s.NextInPath("docker-c1"); next == nil || next.ID != "docker-c2" {
		t.Errorf("NextInPath(docker-c1) = %v, want docker-c2", next)
	}
	if next := s.NextInPath("docker-c2"); next != nil {
		t.Errorf("NextInPath(docker-c2) = %v, want nil (end of track), not basics", next.ID)
	}
	if next := s.NextInPath("docker-b1"); next == nil || next.ID != "docker-b2" {
		t.Errorf("NextInPath(docker-b1) = %v, want docker-b2", next)
	}
	if next := s.NextInPath("missing"); next != nil {
		t.Errorf("NextInPath(missing) = %v, want nil", next.ID)
	}
}

func TestFirstByID(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "docker", "alpha"), "a.yaml", `
zulu:
  title: Zulu
  order: 1
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "core"), "b.yaml", `
alpha:
  title: Alpha
  order: 9
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "linux", "free"), "c.yaml", `
mike:
  title: Mike
  order: 1
  checks: [{run: [ls]}]
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Scenario ID wins, not mount path or order: alpha sorts before mike/zulu.
	if first := s.FirstByID(); first == nil || first.ID != "alpha" {
		t.Errorf("FirstByID() = %v, want alpha", first)
	}

	if first := (Scenarios{{ID: "only"}}).FirstByID(); first == nil || first.ID != "only" {
		t.Errorf("FirstByID(single) = %v, want only", first)
	}

	if first := (Scenarios{}).FirstByID(); first != nil {
		t.Errorf("FirstByID(empty) = %v, want nil", first)
	}
}

func TestFirstInPath(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: One
  order: 1
  checks: [{run: [ls]}]
linux-2:
  title: Two
  order: 2
  checks: [{run: [ls]}]
linux-3:
  title: Three
  order: 3
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "basics"), "b.yaml", `
docker-b1:
  title: Basics One
  order: 1
  checks: [{run: [ls]}]
docker-b2:
  title: Basics Two
  order: 2
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "compose"), "c.yaml", `
docker-c1:
  title: Compose One
  order: 1
  checks: [{run: [ls]}]
docker-c2:
  title: Compose Two
  order: 2
  checks: [{run: [ls]}]
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// from anywhere in a track, the head is the lowest order of that track
	if head := s.FirstInPath("linux-3"); head == nil || head.ID != "linux-1" {
		t.Errorf("FirstInPath(linux-3) = %v, want linux-1", head)
	}
	if head := s.FirstInPath("linux-1"); head == nil || head.ID != "linux-1" {
		t.Errorf("FirstInPath(linux-1) = %v, want itself", head)
	}
	// tracks never cross, and collections inside one path are separate
	if head := s.FirstInPath("docker-c2"); head == nil || head.ID != "docker-c1" {
		t.Errorf("FirstInPath(docker-c2) = %v, want docker-c1 (not docker-b1)", head)
	}
	if head := s.FirstInPath("docker-b2"); head == nil || head.ID != "docker-b1" {
		t.Errorf("FirstInPath(docker-b2) = %v, want docker-b1", head)
	}
	if head := s.FirstInPath("missing"); head != nil {
		t.Errorf("FirstInPath(missing) = %v, want nil", head.ID)
	}
}

func TestReportNamesEveryCheck(t *testing.T) {
	s := Scenario{Checks: []Check{
		{Name: "config"},
		{},
	}}

	got := s.Report(nil)
	if len(got) != 2 {
		t.Fatalf("report has %d checks, want 2", len(got))
	}
	if got[0].Name != "config" || got[1].Name != "Check 2" {
		t.Errorf("names = %q/%q", got[0].Name, got[1].Name)
	}
	if !got[0].Authored || got[1].Authored {
		t.Errorf("authored = %v/%v, want true/false", got[0].Authored, got[1].Authored)
	}
	if got[0].Passed || got[1].Passed {
		t.Errorf("a nil container must not pass checks: %+v", got)
	}
}

func TestMissingCommands(t *testing.T) {
	lines := []string{
		"cd /workspace",
		"mkdir notes && cd notes",
		"FOO=1 echo hello playground",
		"cp a b",
		"  mv b c  ",
		"wc -l < sorted.txt",
		"",
		"grep -rn needle /workspace",
	}

	tests := []struct {
		name     string
		required []string
		lines    []string
		want     []string
	}{
		{
			name:     "every required command seen",
			required: []string{"mkdir", "echo", "cp", "mv", "wc", "grep"},
			lines:    lines,
			want:     nil,
		},
		{
			name:     "unseen commands are reported, in scenario order",
			required: []string{"mkdir", "sort", "rm"},
			lines:    lines,
			want:     []string{"sort", "rm"},
		},
		{
			name:     "flags and arguments never change the verdict",
			required: []string{"sed"},
			lines:    []string{"sed -i 's/a/b/' lines.txt"},
			want:     nil,
		},
		{
			name:     "no requirements means nothing is missing",
			required: nil,
			lines:    []string{"ls"},
			want:     nil,
		},
		{
			name:     "nothing captured misses everything required",
			required: []string{"cp", "rm"},
			lines:    nil,
			want:     []string{"cp", "rm"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Scenario{RequiredCommands: tt.required}
			got := s.MissingCommands(tt.lines)

			if !slices.Equal(got, tt.want) {
				t.Errorf("MissingCommands(%v) = %v, want %v", tt.lines, got, tt.want)
			}
		})
	}
}

func TestKeyIsCanonicalID(t *testing.T) {
	root := t.TempDir()
	// Stale inner ID is ignored; the map key wins.
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "real:\n  id: stale\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, err := s.Get("real")
	if err != nil || got.ID != "real" {
		t.Errorf("Get(real) = (%v, %v), want ID real", got, err)
	}
	if _, err := s.Get("stale"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(stale) = %v, want ErrNotFound (inner id ignored)", err)
	}
}

func TestLoadFollowsSymlinkedRoot(t *testing.T) {
	realRoot := t.TempDir()
	writeYAML(t, filepath.Join(realRoot, "scenarios", "alpha", "one"), "a.yaml", `
alpha-a:
  title: "A"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(realRoot, "scenarios", "beta", "two"), "b.yaml", `
beta-b:
  title: "B"
  instructions: "do b"
  order: 1
  checks: [{run: [ls]}]
`)

	link := filepath.Join(t.TempDir(), "scenarios")
	if err := os.Symlink(filepath.Join(realRoot, "scenarios"), link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	s, err := Load(link)
	if err != nil {
		t.Fatalf("Load(symlinked root): %v", err)
	}
	if len(s) != 2 {
		t.Fatalf("loaded %d scenarios, want 2", len(s))
	}

	want := map[string][2]string{
		"alpha-a": {"alpha", "one"},
		"beta-b":  {"beta", "two"},
	}
	for _, sc := range s {
		got := want[sc.ID]
		if sc.Path != got[0] || sc.Collection != got[1] {
			t.Errorf("%s = %q/%q, want %q/%q", sc.ID, sc.Path, sc.Collection, got[0], got[1])
		}
	}
}

func TestShouldShowReference(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name string
		flag *bool
		want bool
	}{
		{"default", nil, true},
		{"explicit yes", &yes, true},
		{"graded content opts out", &no, false},
	} {
		s := Scenario{ShowReference: tc.flag}
		if got := s.ShouldShowReference(); got != tc.want {
			t.Errorf("%s: got %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestTrackMetadata(t *testing.T) {
	root := t.TempDir()

	writeYAML(t, filepath.Join(root, "linux", "free"), "_meta.yaml", `
name: "Linux basics"
description: "files and pipes"
order: 2
next: text/free
done: "nice work"
image: "kumite/devops:1"
memory: "256m"
cpus: "0.5"
`)
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: "One"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
`)
	writeYAML(t, filepath.Join(root, "docker", "free"), "_meta.yaml", `
name: "Docker"
listed: false
`)
	writeYAML(t, filepath.Join(root, "docker", "free"), "a.yaml", `
docker-1:
  title: "Run"
  instructions: "do c"
  order: 1
  checks: [{run: [ls]}]
`)
	// no _meta.yaml: the label falls back to the path
	writeYAML(t, filepath.Join(root, "text", "free"), "a.yaml", `
text-1:
  title: "Grep"
  instructions: "do d"
  order: 1
  checks: [{run: [ls]}]
`)

	scenarios, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	linux, err := scenarios.Get("linux-1")
	if err != nil {
		t.Fatal(err)
	}
	if linux.TrackName != "Linux basics" || linux.TrackDescription != "files and pipes" || linux.TrackOrder != 2 {
		t.Errorf("linux metadata = %q/%q/%d", linux.TrackName, linux.TrackDescription, linux.TrackOrder)
	}
	if linux.TrackNext != "text/free" {
		t.Errorf("linux next = %q, want text/free", linux.TrackNext)
	}
	if linux.TrackDone != "nice work" {
		t.Errorf("linux done = %q, want nice work", linux.TrackDone)
	}
	if linux.TrackImage != "kumite/devops:1" || linux.TrackMemory != "256m" || linux.TrackCPUs != "0.5" {
		t.Errorf("linux sandbox = %q/%q/%q", linux.TrackImage, linux.TrackMemory, linux.TrackCPUs)
	}
	if sb := linux.Sandbox(); sb.Image != "kumite/devops:1" || sb.Memory != "256m" || sb.CPUs != "0.5" {
		t.Errorf("linux sandbox spec = %+v", sb)
	}

	docker, err := scenarios.Get("docker-1")
	if err != nil {
		t.Fatal(err)
	}
	if docker.TrackListed {
		t.Error("docker should not be listed")
	}

	text, err := scenarios.Get("text-1")
	if err != nil {
		t.Fatal(err)
	}
	if text.TrackName != "Text" {
		t.Errorf("fallback label = %q, want Text", text.TrackName)
	}

	tracks := scenarios.Tracks()
	if len(tracks) != 2 {
		t.Fatalf("tracks = %d, want 2 (hidden excluded)", len(tracks))
	}
	if tracks[0].Name != "Linux basics" || tracks[0].Count != 1 {
		t.Errorf("first track = %+v", tracks[0])
	}
	if tracks[1].Name != "Text" {
		t.Errorf("second track = %+v", tracks[1])
	}
}

func TestFirstByIDSkipsUnlisted(t *testing.T) {
	hidden := Scenario{ID: "aaa-hidden", TrackListed: false}
	listed := Scenario{ID: "zzz-listed", TrackListed: true}

	if got := (Scenarios{hidden, listed}).FirstByID(); got == nil || got.ID != listed.ID {
		t.Errorf("first = %v, want the listed scenario", got)
	}

	// With nothing listed, fall back to the lowest id rather than nil.
	other := Scenario{ID: "bbb-hidden", TrackListed: false}
	if got := (Scenarios{other, hidden}).FirstByID(); got == nil || got.ID != hidden.ID {
		t.Errorf("fallback first = %v, want aaa-hidden", got)
	}
}

func TestNextTrackMustExist(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "_meta.yaml", "next: nope/free\n")
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: "One"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
`)

	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "next track") {
		t.Fatalf("load = %v, want a dangling-next error", err)
	}
}

func TestLinks(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", `
linux-1:
  title: "One"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
  links:
    - label: "GNU sed manual"
      url: "https://www.gnu.org/software/sed/manual/sed.html"
`)

	s, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	task := s[0].Task()
	if len(task.Links) != 1 || task.Links[0].Label != "GNU sed manual" {
		t.Fatalf("task links = %+v", task.Links)
	}

	bad := t.TempDir()
	writeYAML(t, filepath.Join(bad, "linux", "free"), "a.yaml", `
linux-1:
  title: "One"
  instructions: "do a"
  order: 1
  checks: [{run: [ls]}]
  links:
    - label: "insecure"
      url: "http://example.test/manual"
`)
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "https URL") {
		t.Fatalf("load = %v, want an https link error", err)
	}
}
