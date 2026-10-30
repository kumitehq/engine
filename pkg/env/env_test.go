package env

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Fixtures for the trimmed, validated paths. Anything shorter than
// minSecretLen is rejected at Setup.
const (
	testSecret = "test-secret-0123456789abcdef0123456789"
	testShared = "shared-secret-0123456789abcdef012345"
)

func TestLookupFallback(t *testing.T) {
	if got := lookup("NON_EXISTENT_VAR_123", "fallback"); got != "fallback" {
		t.Errorf("lookup() = %q, want fallback", got)
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("KE_BIND_ADDR", "127.0.0.1:9999")
	t.Setenv("KE_SCENARIOS_PATH", "/srv/scenarios")
	t.Setenv("KE_SECRET", testSecret)
	t.Setenv("KE_ENVIRONMENT", "  dev  ")
	t.Setenv("KE_ENTRY_SCENARIO", "  hello  ")
	t.Setenv("KUMITE_SHARED_SECRET", "  "+testShared+"  ")
	t.Setenv("KE_MAX_POOL_SIZE", "2")

	Setup()

	if got := BindAddr(); got != "127.0.0.1:9999" {
		t.Errorf("BindAddr() = %q, want 127.0.0.1:9999", got)
	}
	if got := ScenariosPath(); got != "/srv/scenarios" {
		t.Errorf("ScenariosPath() = %q, want /srv/scenarios", got)
	}
	if got := Secret(); got != testSecret {
		t.Errorf("Secret() = %q, want the configured value", got)
	}
	if got := Environment(); got != "dev" {
		t.Errorf("Environment() = %q, want dev", got)
	}
	if got := EntryScenario(); got != "hello" {
		t.Errorf("EntryScenario() = %q, want hello", got)
	}
	if got := SharedSecret(); got != testShared {
		t.Errorf("SharedSecret() = %q, want the trimmed value", got)
	}
	if got := ProgressSecret(); got != testShared {
		t.Errorf("ProgressSecret() = %q, want the shared value", got)
	}
	if got := MaxPoolSize(); got != 2 {
		t.Errorf("MaxPoolSize() = %d, want 2", got)
	}
	if !IsDevelopment() {
		t.Error("IsDevelopment() = false, want true")
	}
}

// Any value other than dev behaves as prod, so a typo or an unknown
// deployment label never turns on the dev tools.
func TestEnvironmentUnknownIsProd(t *testing.T) {
	t.Setenv("KE_ENVIRONMENT", "staging")

	Setup()

	if IsDevelopment() {
		t.Error("IsDevelopment() = true for staging, want false")
	}
}

func TestCheckSecret(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"unset", "", false},
		{"one char", "a", true},
		{"below the floor", strings.Repeat("x", minSecretLen-1), true},
		{"at the floor", strings.Repeat("x", minSecretLen), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSecret("KE_SECRET", tc.value)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkSecret(%q) error = %v, wantErr %v", tc.value, err, tc.wantErr)
			}
		})
	}
}

// TestEmptySecretFallsBack covers the bug where an explicitly empty
// KE_SECRET= was treated as a key: the progress cookie would be sealed with
// nothing. Whitespace counts as empty, and the value must not change between
// calls, or a seal and the matching unseal would use different keys.
func TestEmptySecretFallsBack(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"empty", ""},
		{"whitespace", "   "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("KE_SECRET", tc.value)
			Setup()

			got := Secret()
			if len(got) != 64 {
				t.Fatalf("Secret() = %q, want a generated 64-char hex", got)
			}
			if Secret() != got {
				t.Error("Secret() changed between calls")
			}
			if ProgressSecret() != got {
				t.Errorf("ProgressSecret() = %q, want the KE_SECRET fallback", ProgressSecret())
			}
		})
	}
}

func TestDrainGrace(t *testing.T) {
	t.Setenv("KE_DRAIN_GRACE", "5m")
	Setup()
	if got := DrainGrace(); got != 5*time.Minute {
		t.Errorf("DrainGrace() = %v, want 5m", got)
	}

	t.Setenv("KE_DRAIN_GRACE", "nonsense")
	Setup()
	if got := DrainGrace(); got != 30*time.Minute {
		t.Errorf("DrainGrace() = %v, want the 30m default", got)
	}
}

// TestLoadDefaults leaves the process env unset and overwrites the package
// vars, so it must run last: it cannot use t.Setenv (which restores) to prove
// the fallback path, and LookupEnv treats an empty value as set.
func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{
		"KE_BIND_ADDR", "KE_SCENARIOS_PATH",
		"KE_SECRET", "KE_ENVIRONMENT",
		"KE_ENTRY_SCENARIO", "KUMITE_SHARED_SECRET",
		"KE_MAX_POOL_SIZE",
	} {
		os.Unsetenv(k)
	}

	Setup()

	if got := BindAddr(); got != "0.0.0.0:8000" {
		t.Errorf("BindAddr() = %q, want 0.0.0.0:8000", got)
	}
	if got := ScenariosPath(); got != "var/scenarios" {
		t.Errorf("ScenariosPath() = %q, want var/scenarios", got)
	}
	if got := Secret(); len(got) != 64 {
		t.Errorf("Secret() = %q, want a generated 64-char hex", got)
	}
	if got := Environment(); got != "prod" {
		t.Errorf("Environment() = %q, want prod", got)
	}
	if got := EntryScenario(); got != "" {
		t.Errorf("EntryScenario() = %q, want empty", got)
	}
	if got := SharedSecret(); got != "" {
		t.Errorf("SharedSecret() = %q, want empty", got)
	}
	if got := ProgressSecret(); got != Secret() {
		t.Errorf("ProgressSecret() = %q, want KE_SECRET fallback", got)
	}
	if got := MaxPoolSize(); got != 20 {
		t.Errorf("MaxPoolSize() = %d, want 20", got)
	}
	if IsDevelopment() {
		t.Error("IsDevelopment() = true with no env, want false")
	}
}
