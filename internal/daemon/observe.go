package daemon

import (
	"context"
	"time"

	"github.com/Monish0306/cpguard/internal/pipeline"
	"github.com/Monish0306/cpguard/internal/probe"
	pb "github.com/Monish0306/cpguard/proto"
)

// Observer watches a region and says whether the rollout may continue.
type Observer interface {
	Observe(context.Context, probe.Observation) probe.Verdict
}

type watchKey struct {
	epoch  uint64
	state  pb.EpochState
	region int // index into regions
}

type observed struct {
	key watchKey
	v   probe.Verdict
}

// stopWatch cancels the running observation.
func (c *Coordinator) stopWatch() {
	if c.cancelWatch != nil {
		c.cancelWatch()
		c.cancelWatch = nil
	}
	c.watching = watchKey{}
}

// observation describes what to probe for the region at index i. The next
// region still runs the old config, so it serves as the control.
func (c *Coordinator) observation(e *pb.Epoch, i int) probe.Observation {
	o := probe.Observation{
		Candidate:   probe.Target{URL: c.urls[c.regions[i]], Hosts: probe.Hosts(e.Payload)},
		ControlRate: c.cur.controlRate,
	}
	if i+1 < len(c.regions) {
		hosts := o.Candidate.Hosts
		if good, err := c.log.LatestCommitted(); err == nil && good != nil {
			hosts = probe.Hosts(good.Payload)
		}
		o.Control = &probe.Target{URL: c.urls[c.regions[i+1]], Hosts: hosts}
	}
	return o
}

// watch starts observing region i in the background, once.
func (c *Coordinator) watch(ctx context.Context, e *pb.Epoch, i int) {
	key := watchKey{epoch: e.Id, state: e.State, region: i}
	if c.watching == key {
		return
	}
	c.stopWatch()
	o := c.observation(e, i)
	wctx, cancel := context.WithCancel(ctx)
	c.watching, c.cancelWatch = key, cancel
	go func() {
		v := c.observer.Observe(wctx, o)
		select {
		case c.observed <- observed{key: key, v: v}:
		case <-wctx.Done():
		}
	}()
}

func (c *Coordinator) onObserved(r observed) {
	if r.key != c.watching {
		return // from a watch that no longer matters
	}
	c.stopWatch()
	// A crash report may have moved the epoch while the watch was finishing.
	e, err := c.log.InFlight()
	if err != nil || e == nil || e.Id != r.key.epoch || e.State != r.key.state {
		return
	}
	region := c.regions[r.key.region]
	reason := region + ": " + r.v.Reason
	c.cur.controlRate = r.v.ControlRate
	switch {
	case r.v.Outcome == probe.Trip:
		c.apply(e.Id, pipeline.BreakerTrip, reason)
	case r.v.Outcome != probe.Pass:
		c.apply(e.Id, pipeline.InfraError, reason)
	case e.State == pipeline.Soak:
		c.apply(e.Id, pipeline.SoakPass, reason)
	default:
		c.cur.region++
		c.cur.waiting = time.Now()
		if c.cur.region < len(c.regions) {
			c.apply(e.Id, pipeline.RegionPass, reason)
		}
	}
}

// stepPromote rolls out to the remaining regions, one at a time.
func (c *Coordinator) stepPromote(ctx context.Context, e *pb.Epoch, now time.Time, ensure func(string)) {
	if c.cur.region >= len(c.regions) {
		if c.apply(e.Id, pipeline.AllPass, "all regions passed") {
			for _, region := range c.regions {
				c.sendTo(region, commitMsg(e))
			}
		}
		return
	}
	region := c.regions[c.cur.region]
	ensure(region)
	switch {
	case !c.cur.acked[region]:
		if now.Sub(c.cur.waiting) > ackTimeout {
			c.apply(e.Id, pipeline.AckTimeout, "no reply from "+region)
		}
	case c.sessions[region] == nil:
		c.apply(e.Id, pipeline.InfraError, region+" disconnected")
	default:
		c.watch(ctx, e, c.cur.region)
	}
}
