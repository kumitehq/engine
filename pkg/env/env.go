package env

import (
	"os"
	"strconv"
	"strings"

	"github.com/tjblackheart/tpg/pkg/utils"
)

var (
	addr, path, secret, environment, entryScenario string
	maxPoolSize                                    int
)

func init() { Setup() }

func Setup() {
	addr = lookup("TP_BIND_ADDR", "0.0.0.0:8000")
	path = lookup("TP_DATA_PATH", "var")
	secret = lookup("TP_SECRET", utils.Secret())
	environment = strings.TrimSpace(lookup("TP_ENVIRONMENT", "prod"))
	entryScenario = strings.TrimSpace(lookup("TP_ENTRY_SCENARIO", ""))

	maxPoolSize = 20
	if val := lookup("TP_MAX_POOL_SIZE", "20"); val != "" {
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
func IsDevelopment() bool   { return environment == "dev" }
func MaxPoolSize() int      { return maxPoolSize }

func lookup(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
