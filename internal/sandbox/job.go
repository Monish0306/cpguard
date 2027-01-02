// Package sandbox validates a candidate config by running the real worker on it
// in a disposable, isolated container before any region sees it.
package sandbox

// Probe is a request sent to every route of a candidate. Phase 7 adds one for
// each learned antibody.
type Probe struct {
	Name        string   `json:"name"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	HeaderNames []string `json:"header_names,omitempty"`
}

// Job is sent to the sandbox on standard input.
type Job struct {
	Config []byte  `json:"config"`
	Extra  []Probe `json:"extra,omitempty"`
}

// Result is the verdict, printed on standard output.
type Result struct {
	Pass   bool   `json:"pass"`
	Reason string `json:"reason"`
}

// fixedProbes run on every candidate.
var fixedProbes = []Probe{
	{Name: "root", Method: "GET", Path: "/"},
	{Name: "health", Method: "GET", Path: "/healthz"},
}
