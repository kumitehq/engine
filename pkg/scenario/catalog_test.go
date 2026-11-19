package scenario

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCatalogReload(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	c := NewCatalogFor(s, root)

	writeYAML(t, filepath.Join(root, "linux", "free"), "b.yaml", "b:\n  title: B\n  order: 2\n  checks: [{run: [ls]}]\n")
	if err := c.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	if got := len(c.Current()); got != 2 {
		t.Errorf("scenarios = %d, want 2", got)
	}
	if st := c.Status(); st.Scenarios != 2 || st.Hash == "" || st.LastError != "" {
		t.Errorf("status = %+v", st)
	}
}

func TestCatalogKeepsPreviousOnError(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	c := NewCatalogFor(s, root)

	writeYAML(t, filepath.Join(root, "linux", "free"), "b.yaml", "broken: [\n")
	if err := c.Reload(); err == nil {
		t.Fatal("Reload with broken YAML = nil error")
	}

	if got := len(c.Current()); got != 1 {
		t.Errorf("scenarios after failed reload = %d, want 1", got)
	}
	if st := c.Status(); st.LastError == "" {
		t.Error("status lost the reload error")
	}
}

func TestCatalogWatch(t *testing.T) {
	root := t.TempDir()
	writeYAML(t, filepath.Join(root, "linux", "free"), "a.yaml", "a:\n  title: A\n  order: 1\n  checks: [{run: [ls]}]\n")

	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	c := NewCatalogFor(s, root)
	stop := c.Watch(10 * time.Millisecond)
	defer stop()

	writeYAML(t, filepath.Join(root, "linux", "free"), "b.yaml", "b:\n  title: B\n  order: 2\n  checks: [{run: [ls]}]\n")

	deadline := time.Now().Add(2 * time.Second)
	for len(c.Current()) != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := len(c.Current()); got != 2 {
		t.Errorf("scenarios after watch = %d, want 2", got)
	}
}
