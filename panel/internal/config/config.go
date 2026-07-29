package config

import (
	"os"
)

type Config struct {
	ListenAddr string
	DBPath     string
}

func Load() Config {
	return Config{
		ListenAddr: getEnv("PANEL_LISTEN_ADDR", ":8080"),
		DBPath:     getEnv("PANEL_DB_PATH", "panel.db"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
