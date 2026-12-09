package buildinfo

import (
	"fmt"
	"runtime/debug"
	"strings"
)

var (
	Name    = "engine"
	Version = ""
	Commit  = ""
	Date    = ""
)

// String returns the printable build info.
func String() string { return Long() }

// Long returns product, version, commit and build time. Injected
// values win, otherwise it returns the baked in VCS info.
func Long() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Short()
	}

	commit, date := Commit, Date
	for _, kv := range info.Settings {
		switch kv.Key {
		case "vcs.revision":
			if commit == "" && len(kv.Value) >= 6 {
				commit = kv.Value[:6]
			}
		case "vcs.time":
			if date == "" {
				date = kv.Value
			}
		}
	}

	version := Version
	if version == "" {
		version = info.Main.Version
	}

	if version == "" || version == "(devel)" {
		version = "dev"
	}

	parts := []string{Name, " ", version}
	if commit != "" && !strings.Contains(version, commit) {
		parts = append(parts, " (", commit, ")")
	}

	if date != "" {
		parts = append(parts, ", ", date)
	}

	return strings.Join(parts, "")
}

// Short returns the product and version only.
func Short() string {
	version := Version
	if version == "" {
		version = "dev"
	}
	return fmt.Sprintf("%s %s", Name, version)
}
