package env

import (
	"os"
	"strconv"
	"strings"

	"github.com/tjblackheart/kumite-engine/pkg/utils"
)

var (
	addr, path, secret, environment, entryScenario, clientSecret string
	maxPoolSize                                                  int
)

func init() { Setup() }

func Setup() {
	addr = lookup("KE_BIND_ADDR", "0.0.0.0:8000")
	path = lookup("KE_DATA_PATH", "var")
	secret = lookup("KE_SECRET", utils.Secret())
	environment = strings.TrimSpace(lookup("KE_ENVIRONMENT", "prod"))
	entryScenario = strings.TrimSpace(lookup("KE_ENTRY_SCENARIO", ""))
	clientSecret = strings.TrimSpace(lookup("KE_CLIENT_SECRET", ""))

	maxPoolSize = 20
	if val := lookup("KE_MAX_POOL_SIZE", "20"); val != "" {
		if n, err := strconv.Atoi(val); err == nil {
			maxPoolSize = max(n, 1)
		}
	}
}

func BindAddr() string      { return addr }
func DataPath() string      { return path }
func Secret() string        { return secret }
func Environment() string   { return environment }
func EntryScenario() string { return entryScenario }
func ClientSecret() string  { return clientSecret }
func IsDevelopment() bool   { return environment == "dev" }
func MaxPoolSize() int      { return maxPoolSize }

func lookup(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
