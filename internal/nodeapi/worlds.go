package nodeapi

// WorldState answers GET /v1/servers/{id}/world: what a node knows about a
// server that its panel thinks is waiting for a world.
type WorldState struct {
	// Import is the last import whose world was put in place completely.
	Import string `json:"import,omitempty"`
	// Started: its game was started at least once.
	Started bool `json:"started"`
	// KnownMS is how many milliseconds ago the node heard of the server first, 0 = not known.
	KnownMS int64 `json:"known_ms"`
}
