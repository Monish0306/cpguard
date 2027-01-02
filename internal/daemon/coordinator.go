package daemon

import (
	"context"
	"log"
	"slices"
	"time"

	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
)

const (
	ackTimeout     = 15 * time.Second
	reconnectGrace = 10 * time.Second
)

type session struct {
	region string
	send   chan *pb.DaemonMessage
}

type incoming struct {
	from *session
	msg  *pb.AgentMessage // nil means the stream closed
}

// rollout is what has happened so far for the epoch in flight.
type rollout struct {
	id      uint64
	state   pb.EpochState
	since   time.Time       // when this state began
	sent    map[string]bool // regions holding the candidate
	acked   map[string]bool
	region  int       // index being promoted
	waiting time.Time // when the current region started
	healthy time.Time // when the current region ACKed
}

// Coordinator drives rollouts over the agent streams. The first region is the
// canary. All its state is owned by the goroutine that runs Run.
type Coordinator struct {
	pb.UnimplementedPropagationServer
	log     *epochlog.Log
	regions []string
	observe time.Duration

	in       chan incoming
	sessions map[string]*session
	cur      rollout

	validator  Validator
	validating uint64 // epoch in the sandbox
	verdicts   chan verdict
}

// NewCoordinator observes each region for observe before moving on.
func NewCoordinator(l *epochlog.Log, regions []string, observe time.Duration, v Validator) *Coordinator {
	return &Coordinator{
		log: l, regions: regions, observe: observe,
		in: make(chan incoming, 64), sessions: map[string]*session{},
		validator: v, verdicts: make(chan verdict, 1),
	}
}

// Connect serves one agent stream.
func (c *Coordinator) Connect(stream pb.Propagation_ConnectServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	s := &session{region: first.GetRegister().GetRegion(), send: make(chan *pb.DaemonMessage, 16)}
	if !slices.Contains(c.regions, s.region) {
		log.Printf("refusing unknown region %q", s.region)
		return nil
	}
	ctx := stream.Context()
	deliver := func(m *pb.AgentMessage) bool {
		select {
		case c.in <- incoming{from: s, msg: m}:
			return true
		case <-ctx.Done():
			return false
		}
	}
	if !deliver(first) {
		return ctx.Err()
	}
	go func() {
		for {
			m, err := stream.Recv()
			if err != nil || !deliver(m) {
				break
			}
		}
		c.in <- incoming{from: s}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-s.send:
			if err := stream.Send(m); err != nil {
				return err
			}
		}
	}
}

func (c *Coordinator) sendTo(region string, m *pb.DaemonMessage) bool {
	s := c.sessions[region]
	if s == nil {
		return false
	}
	select {
	case s.send <- m:
		return true
	default:
		return false
	}
}

func prepare(e *pb.Epoch) *pb.DaemonMessage {
	return &pb.DaemonMessage{Body: &pb.DaemonMessage_Prepare{Prepare: &pb.Prepare{Epoch: e}}}
}

func commitMsg(e *pb.Epoch) *pb.DaemonMessage {
	return &pb.DaemonMessage{Body: &pb.DaemonMessage_Commit{Commit: &pb.Commit{EpochId: e.Id, Sha256: e.Sha256}}}
}

func (c *Coordinator) apply(id uint64, ev pipeline.Event, reason string) bool {
	e, rb, err := c.log.Apply(id, ev, reason)
	if err != nil {
		log.Printf("apply %s: %v", ev, err)
		return false
	}
	log.Printf("epoch %d %s -> %s (%s)", id, ev, e.State, reason)
	if rb != nil {
		log.Printf("created rollback epoch %d", rb.Id)
	}
	return true
}

func (c *Coordinator) onMessage(in incoming) {
	region := in.from.region
	if in.msg == nil {
		if c.sessions[region] == in.from {
			delete(c.sessions, region)
			delete(c.cur.sent, region)
			log.Printf("%s disconnected", region)
		}
		return
	}
	switch body := in.msg.Body.(type) {
	case *pb.AgentMessage_Register:
		c.sessions[region] = in.from
		delete(c.cur.sent, region) // a restarted agent has lost the candidate
		delete(c.cur.acked, region)
		log.Printf("%s registered at LKG epoch %d", region, body.Register.LkgEpoch)
		c.catchUp(region, body.Register.LkgSha256)
	case *pb.AgentMessage_Ack:
		if body.Ack.Committed {
			return
		}
		if body.Ack.EpochId == c.cur.id && c.cur.acked != nil {
			c.cur.acked[region] = true
		}
		// An agent catching up on an epoch that is already decided.
		if e, err := c.log.Get(body.Ack.EpochId); err == nil && e.State == pipeline.Committed {
			c.sendTo(region, commitMsg(e))
		}
	case *pb.AgentMessage_Nack:
		c.onFailure(region, body.Nack.EpochId, pipeline.Nack, body.Nack.Reason)
	case *pb.AgentMessage_CrashReport:
		r := body.CrashReport
		log.Printf("%s crash report for epoch %d: %s (%d requests captured)",
			region, r.EpochId, r.Signature, len(r.RecentRequests))
		c.onFailure(region, r.EpochId, pipeline.Crash, r.Signature)
	}
}

// catchUp brings an idle region that missed a commit up to date.
func (c *Coordinator) catchUp(region, sum string) {
	busy, err := c.log.InFlight()
	if err != nil || busy != nil {
		return
	}
	good, err := c.log.LatestCommitted()
	if err == nil && good != nil && good.Sha256 != sum {
		c.sendTo(region, prepare(good))
	}
}

func (c *Coordinator) onFailure(region string, id uint64, ev pipeline.Event, reason string) {
	e, err := c.log.InFlight()
	if err != nil || e == nil || e.Id != id {
		log.Printf("%s: report for epoch %d, which is not in flight", region, id)
		return
	}
	if e.Kind == pb.EpochKind_EPOCH_KIND_ROLLBACK {
		delete(c.cur.sent, region) // send it again
		return
	}
	c.apply(id, ev, region+": "+reason)
}

// step advances the epoch in flight as far as current facts allow.
func (c *Coordinator) step(ctx context.Context, now time.Time) {
	e, err := c.log.InFlight()
	if err != nil {
		log.Printf("read log: %v", err)
		return
	}
	if e == nil {
		c.cur = rollout{}
		return
	}
	if c.cur.id != e.Id {
		c.cur = rollout{id: e.Id, sent: map[string]bool{}, acked: map[string]bool{}, region: 1}
	}
	if c.cur.state != e.State {
		c.cur.state, c.cur.since, c.cur.waiting, c.cur.healthy = e.State, now, now, time.Time{}
	}
	for region := range c.cur.sent {
		c.sendTo(region, &pb.DaemonMessage{Body: &pb.DaemonMessage_Renew{Renew: &pb.Renew{EpochId: e.Id}}})
	}
	ensure := func(region string) {
		if !c.cur.sent[region] && c.sendTo(region, prepare(e)) {
			c.cur.sent[region] = true
		}
	}
	rollingBack := e.Kind == pb.EpochKind_EPOCH_KIND_ROLLBACK
	canary := c.regions[0]

	switch e.State {
	case pipeline.Pending:
		c.apply(e.Id, pipeline.Start, "started")
	case pipeline.Shadow:
		c.startValidation(ctx, e)
	case pipeline.Canary:
		ensure(canary)
		if c.cur.acked[canary] {
			c.apply(e.Id, pipeline.Ack, "canary is running it")
		} else if now.Sub(c.cur.since) > ackTimeout {
			c.apply(e.Id, pipeline.AckTimeout, "no reply from canary")
		}
	case pipeline.Soak:
		if c.sessions[canary] == nil {
			c.apply(e.Id, pipeline.InfraError, "canary disconnected")
		} else if now.Sub(c.cur.since) >= c.observe {
			c.apply(e.Id, pipeline.SoakPass, "canary stayed up")
		}
	case pipeline.Promoting:
		if rollingBack {
			c.stepRollback(e, now, ensure)
			return
		}
		c.stepPromote(e, now, ensure)
	}
}

func (c *Coordinator) stepPromote(e *pb.Epoch, now time.Time, ensure func(string)) {
	if c.cur.region < len(c.regions) {
		region := c.regions[c.cur.region]
		ensure(region)
		switch {
		case !c.cur.acked[region]:
			if now.Sub(c.cur.waiting) > ackTimeout {
				c.apply(e.Id, pipeline.AckTimeout, "no reply from "+region)
			}
			return
		case c.cur.healthy.IsZero():
			c.cur.healthy = now
			return
		case c.sessions[region] == nil:
			c.apply(e.Id, pipeline.InfraError, region+" disconnected")
			return
		case now.Sub(c.cur.healthy) < c.observe:
			return
		}
		c.cur.region++
		c.cur.waiting, c.cur.healthy = now, time.Time{}
		if c.cur.region < len(c.regions) {
			c.apply(e.Id, pipeline.RegionPass, region+" stayed up")
			return
		}
	}
	if c.apply(e.Id, pipeline.AllPass, "all regions passed") {
		for _, region := range c.regions {
			c.sendTo(region, commitMsg(e))
		}
	}
}

func (c *Coordinator) stepRollback(e *pb.Epoch, now time.Time, ensure func(string)) {
	done := len(c.sessions) > 0 &&
		(len(c.sessions) == len(c.regions) || now.Sub(c.cur.since) > reconnectGrace)
	for region := range c.sessions {
		ensure(region)
		done = done && c.cur.acked[region]
	}
	if done && c.apply(e.Id, pipeline.AllPass, "connected regions restored") {
		for region := range c.sessions {
			c.sendTo(region, commitMsg(e))
		}
	}
}

// Run processes agent messages and advances rollouts until ctx ends.
func (c *Coordinator) Run(ctx context.Context) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case in := <-c.in:
			c.onMessage(in)
		case now := <-tick.C:
			c.step(ctx, now)
		case v := <-c.verdicts:
			c.onVerdict(v)
		}
	}
}
