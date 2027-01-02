// Package agent supervises one region's worker and guards it against replaying
// a bad config. All state is owned by the goroutine that runs Run.
package agent

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/Monish0306/cpguard/internal/lkg"
	pb "github.com/Monish0306/cpguard/proto"
)

const (
	crashLimit   = 2
	crashWindow  = 30 * time.Second
	lease        = 30 * time.Second
	readyTimeout = 5 * time.Second
	restartDelay = 500 * time.Millisecond
)

// candidate is an uncommitted config. It lives only in memory.
type candidate struct {
	snap          lkg.Snapshot
	expires       time.Time
	readyDeadline time.Time
	acked         bool
}

// Agent guards one worker.
type Agent struct {
	region string
	dir    string
	store  *lkg.Store
	runner Runner
	now    func() time.Time

	good      lkg.Snapshot
	meta      lkg.Meta
	cand      *candidate
	gen       int
	crashes   []time.Time
	restartAt time.Time

	out      chan *pb.AgentMessage
	register chan chan *pb.Register
	inbox    chan *pb.DaemonMessage

	restarts atomic.Int64
	epoch    atomic.Uint64
}

// New loads the LKG, saving bootstrap as the first one if there is none.
func New(region, dir string, runner Runner, bootstrap []byte) (*Agent, error) {
	store, err := lkg.Open(dir)
	if err != nil {
		return nil, err
	}
	good, err := store.Load()
	if err != nil {
		good = lkg.Snapshot{SHA256: lkg.Hash(bootstrap), Payload: bootstrap}
		if err := store.Save(good); err != nil {
			return nil, fmt.Errorf("save bootstrap: %w", err)
		}
	}
	meta, err := store.Meta()
	if err != nil {
		return nil, err
	}
	return &Agent{
		region: region, dir: dir, store: store, runner: runner, now: time.Now,
		good: good, meta: meta,
		out:      make(chan *pb.AgentMessage, 32),
		register: make(chan chan *pb.Register),
		inbox:    make(chan *pb.DaemonMessage, 16),
	}, nil
}

// Status is safe to call from any goroutine.
func (a *Agent) Status() (restarts int64, epoch uint64) {
	return a.restarts.Load(), a.epoch.Load()
}

func (a *Agent) send(m *pb.AgentMessage) {
	select {
	case a.out <- m:
	default:
		log.Print("outbox full, message dropped")
	}
}

func (a *Agent) ack(id uint64, sum string, committed bool) {
	a.send(&pb.AgentMessage{Body: &pb.AgentMessage_Ack{Ack: &pb.Ack{
		EpochId: id, Sha256: sum, Committed: committed}}})
}

func (a *Agent) nack(id uint64, reason string) {
	log.Printf("nack epoch %d: %s", id, reason)
	a.send(&pb.AgentMessage{Body: &pb.AgentMessage_Nack{Nack: &pb.Nack{
		EpochId: id, Reason: reason}}})
}

// run writes s to the one file the worker reads and (re)starts the worker.
func (a *Agent) run(s lkg.Snapshot) {
	a.epoch.Store(s.Epoch)
	path := filepath.Join(a.dir, "running.json")
	if err := lkg.WriteAtomic(path, s.Payload); err != nil {
		log.Printf("write running config: %v", err)
		return
	}
	gen, err := a.runner.Start(path)
	a.gen = gen
	if err != nil {
		log.Printf("start worker: %v", err)
		a.restartAt = a.now().Add(time.Second)
	}
}

// revert drops the candidate and returns to the last-known-good config.
func (a *Agent) revert(why string) {
	log.Printf("revert to LKG epoch %d: %s", a.good.Epoch, why)
	a.cand, a.crashes, a.restartAt = nil, nil, time.Time{}
	a.run(a.good)
}

func (a *Agent) onPrepare(e *pb.Epoch) {
	switch {
	case lkg.Hash(e.Payload) != e.Sha256:
		a.nack(e.Id, "hash mismatch")
		return
	case a.meta.IsBad(e.Sha256):
		a.nack(e.Id, "this config crash-looped here before")
		return
	case e.Id < a.meta.HighestEpoch,
		e.Id == a.meta.HighestEpoch && e.Sha256 != a.meta.HighestSHA:
		a.nack(e.Id, "stale epoch")
		return
	}
	a.meta.HighestEpoch, a.meta.HighestSHA = e.Id, e.Sha256
	if err := a.store.SaveMeta(a.meta); err != nil {
		a.nack(e.Id, "cannot persist epoch: "+err.Error())
		return
	}
	snap := lkg.Snapshot{Epoch: e.Id, SHA256: e.Sha256, Payload: e.Payload}
	now := a.now()
	if a.cand != nil && a.cand.snap.Epoch == e.Id {
		a.cand.expires = now.Add(lease)
		if a.cand.acked {
			a.ack(e.Id, e.Sha256, false)
		}
		return
	}
	// Already running this content, for example after a local revert.
	if a.cand == nil && e.Sha256 == a.good.SHA256 {
		a.cand = &candidate{snap: snap, expires: now.Add(lease), acked: true}
		a.epoch.Store(e.Id)
		a.ack(e.Id, e.Sha256, false)
		return
	}
	a.cand = &candidate{snap: snap, expires: now.Add(lease), readyDeadline: now.Add(readyTimeout)}
	a.crashes, a.restartAt = nil, time.Time{}
	a.run(snap)
}

// onCommit is the only place a candidate becomes restart state.
func (a *Agent) onCommit(c *pb.Commit) {
	if a.cand == nil || a.cand.snap.Epoch != c.EpochId || a.cand.snap.SHA256 != c.Sha256 {
		if a.good.SHA256 != c.Sha256 {
			log.Printf("ignoring commit for unknown epoch %d", c.EpochId)
		}
		return
	}
	if err := a.store.Save(a.cand.snap); err != nil {
		log.Printf("save LKG: %v", err)
		return
	}
	a.good, a.cand = a.cand.snap, nil
	a.ack(c.EpochId, c.Sha256, true)
}

func (a *Agent) onDaemon(m *pb.DaemonMessage) {
	switch body := m.Body.(type) {
	case *pb.DaemonMessage_Prepare:
		a.onPrepare(body.Prepare.Epoch)
	case *pb.DaemonMessage_Commit:
		a.onCommit(body.Commit)
	case *pb.DaemonMessage_Renew:
		if a.cand != nil && a.cand.snap.Epoch == body.Renew.EpochId {
			a.cand.expires = a.now().Add(lease)
		}
	}
}

func (a *Agent) onExit(x Exit) {
	if x.Gen != a.gen {
		return // an exit from a worker we have already replaced
	}
	now := a.now()
	a.restarts.Add(1)
	recent := []time.Time{now}
	for _, t := range a.crashes {
		if now.Sub(t) < crashWindow {
			recent = append(recent, t)
		}
	}
	a.crashes = recent
	log.Printf("worker crashed (%d in window): %s", len(recent), x.Detail)
	if len(recent) < crashLimit {
		a.restartAt = now.Add(restartDelay)
		return
	}

	failed := a.good
	var next lkg.Snapshot
	if a.cand != nil && a.cand.snap.SHA256 != a.good.SHA256 {
		failed, next = a.cand.snap, a.good
	} else {
		// The committed config itself is crashing.
		prev, err := a.store.Fallback()
		if err != nil || prev.SHA256 == a.good.SHA256 {
			log.Print("no other config to fall back to; retrying slowly")
			a.restartAt = now.Add(10 * time.Second)
			return
		}
		a.meta.Bad = append(a.meta.Bad, failed.SHA256)
		if err := a.store.SaveMeta(a.meta); err != nil {
			log.Printf("save meta: %v", err)
		}
		a.good, next = prev, prev
	}
	a.send(&pb.AgentMessage{Body: &pb.AgentMessage_CrashReport{CrashReport: &pb.CrashReport{
		EpochId:         failed.Epoch,
		Sha256:          failed.SHA256,
		CrashCount:      uint32(len(recent)),
		Detail:          fmt.Sprintf("%s crashed repeatedly", a.region),
		Signature:       x.Detail,
		RecentRequests:  a.runner.Recent(),
		RevertedToEpoch: next.Epoch,
	}}})
	a.revert("crash loop")
}

func (a *Agent) onTick() {
	now := a.now()
	if !a.restartAt.IsZero() && !now.Before(a.restartAt) {
		a.restartAt = time.Time{}
		if a.cand != nil {
			a.run(a.cand.snap)
		} else {
			a.run(a.good)
		}
	}
	c := a.cand
	if c == nil {
		return
	}
	switch {
	case now.After(c.expires):
		a.revert("candidate not renewed by epochd")
	case !c.acked && a.restartAt.IsZero() && a.runner.Ready():
		c.acked = true
		a.ack(c.snap.Epoch, c.snap.SHA256, false)
	case !c.acked && now.After(c.readyDeadline):
		a.nack(c.snap.Epoch, "worker did not start listening")
		a.revert("not ready")
	}
}

// Run starts the worker from LKG and serves events until ctx ends.
func (a *Agent) Run(ctx context.Context) {
	defer a.runner.Stop()
	a.run(a.good)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case x := <-a.runner.Exits():
			a.onExit(x)
		case m := <-a.inbox:
			a.onDaemon(m)
		case reply := <-a.register:
			reply <- &pb.Register{
				Region: a.region, AgentId: a.region,
				LkgEpoch: a.good.Epoch, LkgSha256: a.good.SHA256,
				HighestEpochSeen: a.meta.HighestEpoch,
			}
		case <-tick.C:
			a.onTick()
		}
	}
}
