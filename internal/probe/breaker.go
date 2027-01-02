// Package probe watches a region with real requests and decides whether the
// config it is running may go further.
package probe

const (
	minSamples = 50
	maxRate    = 0.05
	tripAfter  = 2 // bad windows in a row
)

// Window counts the probes of one interval.
type Window struct{ Total, Errors int }

// Rate is the share of failed probes.
func (w Window) Rate() float64 {
	if w.Total == 0 {
		return 0
	}
	return float64(w.Errors) / float64(w.Total)
}

// Outcome is the result of watching a region.
type Outcome int

// Outcomes of an observation.
const (
	Inconclusive Outcome = iota // we could not decide
	Pass
	Trip
)

// Breaker judges a region's windows against a region still on the old config.
type Breaker struct {
	bad, good int
	shared    bool
}

// Add records one window and reports whether the breaker has tripped. A window
// with too few samples is ignored.
func (b *Breaker) Add(candidate Window, controlRate float64) bool {
	if candidate.Total < minSamples {
		return false
	}
	rate := candidate.Rate()
	switch {
	case rate <= maxRate:
		b.bad, b.shared = 0, false
		b.good++
	case rate <= controlRate+maxRate:
		// The old config fails just as much, so the new one is not to blame.
		b.bad, b.shared = 0, true
	default:
		b.bad++
		b.shared = false
	}
	return b.bad >= tripAfter
}

// Result is the verdict once the watch time is over.
func (b *Breaker) Result() Outcome {
	switch {
	case b.bad >= tripAfter:
		return Trip
	case b.bad == 0 && !b.shared && b.good >= tripAfter:
		return Pass
	default:
		return Inconclusive
	}
}

// Undecided reports a single bad window that needs one more to settle.
func (b *Breaker) Undecided() bool { return b.bad > 0 && b.bad < tripAfter }
