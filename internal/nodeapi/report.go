package nodeapi

import "time"

// Report answers GET /v1/report: what only the node itself knows of what a
// problem report says. Nodes older than this route answer 404. Everything in it
// is a number or one of a few fixed words, see package report.
type Report struct {
	Commit       string `json:"commit"`
	Installation string `json:"installation"`
	// Ended is how the server named by ?server= ended last; nil = it never did,
	// or that was before nodes took note of it.
	Ended *Ending `json:"ended,omitempty"`
}

// Ending is how the last run of a game or an installation ended.
type Ending struct {
	Kind        string    `json:"kind"` // run|install
	Code        int       `json:"code"`
	Signal      string    `json:"signal,omitempty"`
	By          string    `json:"by,omitempty"` // ""=itself|stop|shutdown
	Ready       bool      `json:"ready,omitempty"`
	OutOfMemory bool      `json:"out_of_memory,omitempty"`
	Why         string    `json:"why,omitempty"` // a reason of package report, "" = not known
	At          time.Time `json:"at"`
}
