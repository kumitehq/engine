package env

import (
	"os"
	"testing"
)

func TestLookupFallback(t *testing.T) {
	if got := lookup("NON_EXISTENT_VAR_123", "fallback"); got != "fallback" {
		t.Errorf("lookup() = %q, want fallback", got)
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("TP_BIND_ADDR", "127.0.0.1:9999")
	t.Setenv("TP_DATA_PATH", "/srv/data")
	t.Setenv("TP_SECRET", "topsecret")

	Setup()

	if got := BindAddr(); got != "127.0.0.1:9999" {
		t.Errorf("BindAddr() = %q, want 127.0.0.1:9999", got)
	}
	if got := DataPath(); got != "/srv/data" {
		t.Errorf("DataPath() = %q, want /srv/data", got)
	}
	if got := Secret(); got != "topsecret" {
		t.Errorf("Secret() = %q, want topsecret", got)
	}
}

// TestLoadDefaults leaves the process env unset and overwrites the package
// vars, so it must run last: it cannot use t.Setenv (which restores) to prove
// the fallback path, and LookupEnv treats an empty value as set.
func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"TP_BIND_ADDR", "TP_DATA_PATH", "TP_SECRET"} {
		os.Unsetenv(k)
	}

	Setup()

	if got := BindAddr(); got != "0.0.0.0:8000" {
		t.Errorf("BindAddr() = %q, want 0.0.0.0:8000", got)
	}
	if got := DataPath(); got != "var" {
		t.Errorf("DataPath() = %q, want var", got)
	}
	if got := Secret(); len(got) != 64 {
		t.Errorf("Secret() = %q, want a generated 64-char hex", got)
	}
}
