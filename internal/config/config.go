// Package config loads and validates runtime configuration.
package config

import (
	"os"
)

// Config holds all runtime values for the server.
type Config struct {
	Addr        string
	DatabaseURL string
}

// Load reads configuration from environment variables, applying defaults.
func Load() Config {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/semver?sslmode=disable"
	}
	return Config{
		Addr:        addr,
		DatabaseURL: dbURL,
	}
}
