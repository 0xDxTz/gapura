package config

import "os"

type Config struct {
	PanelURL          string
	NodeID            string
	NodeToken         string
	HeartbeatInterval string
	ListenAddr        string
	StateFile         string
	DataDir           string
}

func Load() Config {
	return Config{
		PanelURL:          getEnv("AGENT_PANEL_URL", "http://localhost:8080"),
		NodeID:            getEnv("AGENT_NODE_ID", ""),
		NodeToken:         getEnv("AGENT_NODE_TOKEN", ""),
		HeartbeatInterval: getEnv("AGENT_HEARTBEAT_INTERVAL", "15s"),
		ListenAddr:        getEnv("AGENT_LISTEN_ADDR", ":8081"),
		StateFile:         getEnv("AGENT_STATE_FILE", "agent-state.json"),
		DataDir:           getEnv("AGENT_DATA_DIR", "data"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
