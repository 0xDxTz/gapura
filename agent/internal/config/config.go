package config

import "os"

type Config struct {
	PanelURL          string
	NodeID            string
	NodeToken         string
	HeartbeatInterval string
}

func Load() Config {
	return Config{
		PanelURL:          getEnv("AGENT_PANEL_URL", "http://localhost:8080"),
		NodeID:            getEnv("AGENT_NODE_ID", ""),
		NodeToken:         getEnv("AGENT_NODE_TOKEN", ""),
		HeartbeatInterval: getEnv("AGENT_HEARTBEAT_INTERVAL", "15s"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
