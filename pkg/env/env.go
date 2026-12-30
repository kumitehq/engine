package env

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kumitehq/engine/pkg/utils"
)

const minSecretLen = 32

var (
	addr, secret                             string
	environment, entryScenario, sharedSecret string
	scenariosPaths                           []string
	maxPoolSize                              int
	drainGrace                               time.Duration
	sessionGrace, sessionSweep               time.Duration
	sessionIdle, sessionMax                  time.Duration
)

func init() { Setup() }

func Setup() {
	addr = lookup("KE_BIND_ADDR", "0.0.0.0:8000")
	scenariosPaths = splitPaths(lookup("KE_SCENARIOS_PATH", "var/scenarios"))
	environment = strings.TrimSpace(lookup("KE_ENVIRONMENT", "prod"))
	entryScenario = strings.TrimSpace(lookup("KE_ENTRY_SCENARIO", ""))
	sharedSecret = strings.TrimSpace(lookup("KUMITE_SHARED_SECRET", ""))

	secret = strings.TrimSpace(lookup("KE_SECRET", ""))
	if secret == "" {
		secret = utils.Secret()
	}

	if err := checkSecret("KE_SECRET", secret); err != nil {
		log.Fatal(err)
	}
	if err := checkSecret("KUMITE_SHARED_SECRET", sharedSecret); err != nil {
		log.Fatal(err)
	}

	maxPoolSize = 20
	if val := lookup("KE_MAX_POOL_SIZE", "20"); val != "" {
		if n, err := strconv.Atoi(val); err == nil {
			maxPoolSize = max(n, 1)
		}
	}

	drainGrace = 30 * time.Minute
	if val := lookup("KE_DRAIN_GRACE", ""); val != "" {
		if d, err := time.ParseDuration(val); err == nil && d >= 0 {
			drainGrace = d
		}
	}

	sessionGrace = positiveDuration("KE_SESSION_GRACE", 5*time.Minute)
	sessionSweep = positiveDuration("KE_SESSION_SWEEP", 30*time.Second)
	sessionIdle = positiveDuration("KE_SESSION_IDLE_TIMEOUT", 15*time.Minute)
	sessionMax = positiveDuration("KE_SESSION_MAX_LIFETIME", 2*time.Hour)
}

// positiveDuration parses a required positive duration env value, falling back
// when unset and refusing a malformed or non-positive value at startup.
func positiveDuration(name string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(lookup(name, ""))
	if raw == "" {
		return fallback
	}

	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Fatalf("%s: want a positive duration like 5m (got %q)", name, raw)
	}

	return d
}

// checkSecret rejects a configured signing key too short to be safe. Empty is
// allowed and falls back to a randomly generated one.
func checkSecret(name, value string) error {
	if value == "" {
		return nil
	}
	if len(value) < minSecretLen {
		return fmt.Errorf("%s must be at least %d characters, or unset it", name, minSecretLen)
	}
	return nil
}

func BindAddr() string { return addr }

// ScenariosPaths is the ordered list of scenario roots.
func ScenariosPaths() []string { return append([]string(nil), scenariosPaths...) }

// ScenariosPath is the list as one string, for logs and old callers.
func ScenariosPath() string { return strings.Join(scenariosPaths, string(os.PathListSeparator)) }

func Secret() string        { return secret }
func Environment() string   { return environment }
func EntryScenario() string { return entryScenario }
func SharedSecret() string  { return sharedSecret }

// ProgressSecret returns the key for kumite-progress: the shared secret when
// configured, otherwise KE_SECRET.
func ProgressSecret() string {
	if sharedSecret != "" {
		return sharedSecret
	}
	return secret
}

func IsDevelopment() bool { return environment == "dev" }
func MaxPoolSize() int    { return maxPoolSize }

// DrainGrace is how long a draining engine waits for live sessions to end.
func DrainGrace() time.Duration { return drainGrace }

// SessionGrace is how long a disconnected shell is held for resume.
func SessionGrace() time.Duration { return sessionGrace }

// SessionSweep is how often detached sessions and expired idle sessions are
// checked for cleanup.
func SessionSweep() time.Duration { return sessionSweep }

// SessionIdleTimeout is how long a live session may go without input.
func SessionIdleTimeout() time.Duration { return sessionIdle }

// SessionMaxLifetime is the hard maximum lifetime of a live session.
func SessionMaxLifetime() time.Duration { return sessionMax }

func splitPaths(raw string) []string {
	var out []string
	for _, p := range filepath.SplitList(raw) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func lookup(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
