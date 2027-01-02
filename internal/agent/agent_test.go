package agent

import (
	"testing"
	"time"

	"github.com/Monish0306/cpguard/internal/lkg"
	pb "github.com/Monish0306/cpguard/proto"
)

type fakeRunner struct{ gen int }

func (f *fakeRunner) Start(string) (int, error)     { f.gen++; return f.gen, nil }
func (f *fakeRunner) Stop()                         {}
func (f *fakeRunner) Ready() bool                   { return true }
func (f *fakeRunner) Exits() <-chan Exit            { return nil }
func (f *fakeRunner) Recent() []*pb.ObservedRequest { return nil }

func setup(t *testing.T) (*Agent, *fakeRunner, *time.Time) {
	t.Helper()
	f := &fakeRunner{}
	a, err := New("canary", t.TempDir(), f, []byte("boot"))
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1000, 0)
	a.now = func() time.Time { return clock }
	a.run(a.good)
	return a, f, &clock
}

func epoch(id uint64, body string) *pb.Epoch {
	return &pb.Epoch{Id: id, Payload: []byte(body), Sha256: lkg.Hash([]byte(body))}
}

func commit(a *Agent, e *pb.Epoch) {
	a.onPrepare(e)
	a.onTick()
	a.onCommit(&pb.Commit{EpochId: e.Id, Sha256: e.Sha256})
}

func crashTwice(a *Agent, f *fakeRunner) {
	a.onExit(Exit{Gen: f.gen, Detail: "panic: x"})
	a.restartAt = time.Time{}
	a.onExit(Exit{Gen: f.gen, Detail: "panic: x"})
}

func wantLKG(t *testing.T, a *Agent, body string) {
	t.Helper()
	got, err := a.store.Load()
	if err != nil || string(got.Payload) != body || string(a.good.Payload) != body {
		t.Fatalf("disk %q, memory %q, err %v; want %q", got.Payload, a.good.Payload, err, body)
	}
}

func TestCrashingCandidateNeverBecomesRestartState(t *testing.T) {
	a, f, _ := setup(t)
	a.onPrepare(epoch(1, "bad"))
	wantLKG(t, a, "boot")
	crashTwice(a, f)
	if a.cand != nil {
		t.Fatal("candidate kept after crash loop")
	}
	wantLKG(t, a, "boot")
	var reported bool
	for len(a.out) > 0 {
		if r := (<-a.out).GetCrashReport(); r != nil {
			reported = r.EpochId == 1 && r.Signature == "panic: x"
		}
	}
	if !reported {
		t.Fatal("no crash report")
	}
}

func TestCommitAndStaleEpoch(t *testing.T) {
	a, _, _ := setup(t)
	commit(a, epoch(2, "v2"))
	wantLKG(t, a, "v2")
	a.onPrepare(epoch(1, "old"))
	if a.cand != nil {
		t.Fatal("accepted an older epoch")
	}
}

func TestUnrenewedCandidateExpires(t *testing.T) {
	a, _, clock := setup(t)
	a.onPrepare(epoch(1, "v1"))
	*clock = clock.Add(lease + time.Second)
	a.onTick()
	if a.cand != nil {
		t.Fatal("candidate outlived its lease")
	}
}

func TestCommittedCrashLoopFallsBack(t *testing.T) {
	a, f, _ := setup(t)
	commit(a, epoch(1, "v1"))
	crashTwice(a, f)
	wantLKG(t, a, "boot")
	a.onPrepare(epoch(2, "v1"))
	if a.cand != nil {
		t.Fatal("accepted a config that crash-looped here")
	}
}
