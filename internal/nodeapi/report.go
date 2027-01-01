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
	// Started is about its last start; nil as above.
	Started *Start `json:"started,omitempty"`
}

// Start is what the ports of a game were like before and after its last start.
type Start struct {
	// Wait is "" when the ports were free, "waiting" while the start is held back
	// until one is, and "waited" afterwards. Nobody had the port then. Why it was
	// taken is not known, so nothing here says it.
	Wait    string `json:"wait,omitempty"`
	Seconds int    `json:"seconds,omitempty"` // that it waited
	// Check is the look at the ports after the game said it was ready: ""=not yet|
	// unfinished|passed|closed|nothing (that the template promises).
	Check string `json:"check,omitempty"`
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
