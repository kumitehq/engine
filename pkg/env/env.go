package env

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tjblackheart/kumite-engine/pkg/utils"
)

const minSecretLen = 32

var (
	addr, scenariosPath, secret              string
	environment, entryScenario, sharedSecret string
	maxPoolSize                              int
	drainGrace                               time.Duration
)

func init() { Setup() }

func Setup() {
	addr = lookup("KE_BIND_ADDR", "0.0.0.0:8000")
	scenariosPath = lookup("KE_SCENARIOS_PATH", "var/scenarios")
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

func BindAddr() string      { return addr }
func ScenariosPath() string { return scenariosPath }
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

// Validate refuses a production configuration that would run without a
// shared secret, leaving the engine open to unsigned traffic.
func Validate() error {
	if IsDevelopment() {
		return nil
	}
	if sharedSecret == "" {
		return errors.New("KUMITE_SHARED_SECRET must be set in production")
	}
	return nil
}

func IsDevelopment() bool { return environment == "dev" }
func MaxPoolSize() int    { return maxPoolSize }

// DrainGrace is how long a draining engine waits for live sessions to end.
func DrainGrace() time.Duration { return drainGrace }

func lookup(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
