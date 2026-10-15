package utils

import (
	"crypto/rand"
	"fmt"
	"log"
	"os"
)

func Env(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}

func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("utils: secret: %s", err)
	}
	return fmt.Sprintf("%x", b)
}
