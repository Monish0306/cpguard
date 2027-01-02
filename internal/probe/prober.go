package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Header marks an authenticated probe. The worker exempts it from quotas and
// does not capture it. It must match cmd/worker.
const Header = "X-Cpguard-Probe"

// Target is one region to send requests to.
type Target struct {
	URL   string
	Hosts []string
}

// Observation is one region to watch, with an optional control region.
type Observation struct {
	Candidate   Target
	Control     *Target
	ControlRate float64 // used when there is no control region left
}

// Verdict is what the watch found.
type Verdict struct {
	Outcome     Outcome
	Reason      string
	ControlRate float64
}

// Hosts lists the hostnames in a config.
func Hosts(config []byte) []string {
	var doc struct {
		Routes []struct {
			Hostname string `json:"hostname"`
		} `json:"routes"`
	}
	if json.Unmarshal(config, &doc) != nil {
		return nil
	}
	var out []string
	for _, r := range doc.Routes {
		if r.Hostname != "" {
			out = append(out, r.Hostname)
		}
	}
	return out
}

// Prober sends Rate requests a second for Duration, judged in Window slices.
type Prober struct {
	Rate     int
	Duration time.Duration
	Window   time.Duration
	Token    string
}

type counter struct {
	mu sync.Mutex
	w  Window
}

func (c *counter) add(ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.w.Total++
	if !ok {
		c.w.Errors++
	}
}

func (c *counter) take() Window {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := c.w
	c.w = Window{}
	return w
}

// send counts connection failures and 5xx replies as errors.
func (p Prober) send(ctx context.Context, client *http.Client, t Target, n int, into *counter) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL+"/", nil)
	if err != nil {
		into.add(false)
		return
	}
	req.Host = t.Hosts[n%len(t.Hosts)]
	req.Header.Set(Header, p.Token)
	resp, err := client.Do(req)
	if ctx.Err() != nil {
		return // cancelled, which says nothing about the region
	}
	if err != nil {
		into.add(false)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	into.add(resp.StatusCode < 500)
}

// Observe watches until the breaker trips or the duration ends.
func (p Prober) Observe(ctx context.Context, o Observation) Verdict {
	if o.Candidate.URL == "" || len(o.Candidate.Hosts) == 0 {
		return Verdict{Outcome: Inconclusive, Reason: "no probe address or no routes"}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	// A new connection each time also proves the port is still listening.
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

	var cand, ctrl counter
	var breaker Breaker
	controlRate := o.ControlRate
	last := Window{}
	tick := time.NewTicker(time.Second / time.Duration(p.Rate))
	defer tick.Stop()
	window := time.NewTicker(p.Window)
	defer window.Stop()
	start := time.Now()

	launch := func(t Target, n int, into *counter) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.send(ctx, client, t, n, into)
		}()
	}
	for n := 0; ; {
		select {
		case <-ctx.Done():
			return Verdict{Outcome: Inconclusive, Reason: "cancelled"}
		case <-tick.C:
			launch(o.Candidate, n, &cand)
			if o.Control != nil && len(o.Control.Hosts) > 0 {
				launch(*o.Control, n, &ctrl)
			}
			n++
		case <-window.C:
			last = cand.take()
			if c := ctrl.take(); c.Total > 0 {
				controlRate = c.Rate()
			}
			reason := fmt.Sprintf("%d of %d probes failed (old config: %.0f%%)",
				last.Errors, last.Total, controlRate*100)
			if breaker.Add(last, controlRate) {
				return Verdict{Outcome: Trip, Reason: reason, ControlRate: controlRate}
			}
			// Finish on time, but let one bad window be confirmed or cleared.
			over := time.Since(start)
			if over >= p.Duration && (!breaker.Undecided() || over >= p.Duration+2*p.Window) {
				return Verdict{Outcome: breaker.Result(), Reason: reason, ControlRate: controlRate}
			}
		}
	}
}
