package env

import (
	"os"

	"github.com/tjblackheart/tpg/pkg/utils"
)

var addr, path, secret string

func Setup() {
	addr = lookup("TP_BIND_ADDR", "0.0.0.0:8000")
	path = lookup("TP_DATA_PATH", "var")
	secret = lookup("TP_SECRET", utils.Secret())
}

func BindAddr() string { return addr }
func DataPath() string { return path }
func Secret() string   { return secret }

func lookup(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
