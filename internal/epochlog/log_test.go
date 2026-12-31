package epochlog

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
)

func open(t *testing.T, path string) *Log {
	t.Helper()
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func apply(t *testing.T, l *Log, id uint64, evs ...pipeline.Event) (rollback *pb.Epoch) {
	t.Helper()
	for _, ev := range evs {
		_, rb, err := l.Apply(id, ev, "test")
		if err != nil {
			t.Fatal(err)
		}
		rollback = rb
	}
	return rollback
}

var toCommit = []pipeline.Event{pipeline.Start, pipeline.ShadowPass,
	pipeline.Ack, pipeline.SoakPass, pipeline.AllPass}

func TestOneRolloutAtATime(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "e.db"))
	if _, err := l.Create([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Create([]byte("b")); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
}

func TestPoisonRollsBackAndBlocks(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "e.db"))
	good, err := l.Create([]byte("good"))
	if err != nil {
		t.Fatal(err)
	}
	apply(t, l, good.Id, toCommit...)

	bad, err := l.Create([]byte("bad"))
	if err != nil {
		t.Fatal(err)
	}
	rb := apply(t, l, bad.Id, pipeline.Start, pipeline.ShadowPass, pipeline.Crash)
	if rb == nil || rb.Id <= bad.Id || string(rb.Payload) != "good" {
		t.Fatalf("want a newer rollback carrying the good config, got %v", rb)
	}
	apply(t, l, rb.Id, pipeline.Start, pipeline.AllPass)

	if _, err := l.Create([]byte("bad")); !errors.Is(err, ErrBlocked) {
		t.Fatalf("got %v, want ErrBlocked", err)
	}
	if _, err := l.Unblock(bad.Sha256, "me", "false alarm"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Create([]byte("bad")); err != nil {
		t.Fatalf("after override: %v", err)
	}
}

func TestReopenKeepsHistoryAndNeverReusesIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := l.Create([]byte("a"))
	if err != nil {
		t.Fatal(err)
	}
	apply(t, l, first.Id, toCommit...)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	l = open(t, path)
	got, err := l.Get(first.Id)
	if err != nil || got.State != pipeline.Committed {
		t.Fatalf("got %v, %v", got, err)
	}
	second, err := l.Create([]byte("b"))
	if err != nil || second.Id <= first.Id || second.ParentLkgId != first.Id {
		t.Fatalf("got %v, %v", second, err)
	}
}

func TestIllegalEventChangesNothing(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "e.db"))
	e, err := l.Create([]byte("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Apply(e.Id, pipeline.AllPass, ""); err == nil {
		t.Fatal("want an error")
	}
	got, err := l.Get(e.Id)
	if err != nil || got.State != pipeline.Pending {
		t.Fatalf("got %v, %v", got, err)
	}
}
