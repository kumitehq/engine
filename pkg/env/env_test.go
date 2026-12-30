package env

import (
	"os"
	"strings"
	"testing"
	"time"
)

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

func TestScenariosPaths(t *testing.T) {
	first, second := "/srv/scenarios", "/srv/extra"
	t.Setenv("KE_SCENARIOS_PATH", first+string(os.PathListSeparator)+second)
	Setup()

	got := ScenariosPaths()
	if len(got) != 2 || got[0] != first || got[1] != second {
		t.Fatalf("ScenariosPaths() = %v, want [%s %s]", got, first, second)
	}
	if want := first + string(os.PathListSeparator) + second; ScenariosPath() != want {
		t.Errorf("ScenariosPath() = %q, want %q", ScenariosPath(), want)
	}
}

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

func TestSessionTiming(t *testing.T) {
	t.Setenv("KE_SESSION_GRACE", "2m")
	t.Setenv("KE_SESSION_SWEEP", "10s")
	t.Setenv("KE_SESSION_IDLE_TIMEOUT", "20m")
	t.Setenv("KE_SESSION_MAX_LIFETIME", "3h")
	Setup()
	if got := SessionGrace(); got != 2*time.Minute {
		t.Errorf("SessionGrace() = %v, want 2m", got)
	}
	if got := SessionSweep(); got != 10*time.Second {
		t.Errorf("SessionSweep() = %v, want 10s", got)
	}
	if got := SessionIdleTimeout(); got != 20*time.Minute {
		t.Errorf("SessionIdleTimeout() = %v, want 20m", got)
	}
	if got := SessionMaxLifetime(); got != 3*time.Hour {
		t.Errorf("SessionMaxLifetime() = %v, want 3h", got)
	}

	os.Unsetenv("KE_SESSION_GRACE")
	os.Unsetenv("KE_SESSION_SWEEP")
	os.Unsetenv("KE_SESSION_IDLE_TIMEOUT")
	os.Unsetenv("KE_SESSION_MAX_LIFETIME")
	Setup()
	if got := SessionGrace(); got != 5*time.Minute {
		t.Errorf("default SessionGrace() = %v, want 5m", got)
	}
	if got := SessionSweep(); got != 30*time.Second {
		t.Errorf("default SessionSweep() = %v, want 30s", got)
	}
	if got := SessionIdleTimeout(); got != 15*time.Minute {
		t.Errorf("default SessionIdleTimeout() = %v, want 15m", got)
	}
	if got := SessionMaxLifetime(); got != 2*time.Hour {
		t.Errorf("default SessionMaxLifetime() = %v, want 2h", got)
	}
}

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{
		"KE_BIND_ADDR", "KE_SCENARIOS_PATH",
		"KE_SECRET", "KE_ENVIRONMENT",
		"KE_ENTRY_SCENARIO", "KUMITE_SHARED_SECRET",
		"KE_MAX_POOL_SIZE", "KE_SESSION_GRACE", "KE_SESSION_SWEEP",
		"KE_SESSION_IDLE_TIMEOUT", "KE_SESSION_MAX_LIFETIME",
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
