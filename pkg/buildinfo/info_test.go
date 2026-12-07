package buildinfo

import (
	"strings"
	"testing"
)

func TestLong(t *testing.T) {
	oldName, oldVersion, oldCommit, oldDate := Name, Version, Commit, Date
	defer func() {
		Name, Version, Commit, Date = oldName, oldVersion, oldCommit, oldDate
	}()

	Name, Version, Commit, Date = "engine", "1.2.3", "abc1234", "2026-01-02T03:04:05Z"

	got := Long()
	for _, want := range []string{"engine 1.2.3", "(abc1234)", "built at 2026-01-02T03:04:05Z", "go"} {
		if !strings.Contains(got, want) {
			t.Errorf("Long() = %q, missing %q", got, want)
		}
	}
}

func TestShort(t *testing.T) {
	oldName, oldVersion := Name, Version
	defer func() { Name, Version = oldName, oldVersion }()

	Name, Version = "engine", "1.2.3"
	if got := Short(); got != "engine 1.2.3" {
		t.Errorf("Short() = %q", got)
	}
}
