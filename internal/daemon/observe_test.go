package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/pipeline"
	"github.com/Monish0306/cpguard/internal/probe"
	pb "github.com/Monish0306/cpguard/proto"
)

type fakeObserver probe.Outcome

func (f fakeObserver) Observe(context.Context, probe.Observation) probe.Verdict {
	return probe.Verdict{Outcome: probe.Outcome(f)}
}

func TestProbeVerdictDecidesNextState(t *testing.T) {
	tests := []struct {
		name string
		out  probe.Outcome
		want pb.EpochState
	}{
		{"healthy", probe.Pass, pipeline.Promoting},
		{"error spike", probe.Trip, pipeline.Poisoned},
		{"cannot tell", probe.Inconclusive, pipeline.Failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := epochlog.Open(filepath.Join(t.TempDir(), "e.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			e, err := l.Create([]byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range []pipeline.Event{pipeline.Start, pipeline.ShadowPass, pipeline.Ack} {
				if _, _, err := l.Apply(e.Id, ev, ""); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			c := NewCoordinator(l, []string{"canary", "b"}, nil, fakeObserver(tt.out), nil)
			c.sessions["canary"] = &session{region: "canary", send: make(chan *pb.DaemonMessage, 16)}
			c.step(ctx, time.Now())
			select {
			case r := <-c.observed:
				c.onObserved(r)
			case <-ctx.Done():
				t.Fatal("no verdict")
			}
			got, err := l.Get(e.Id)
			if err != nil || got.State != tt.want {
				t.Fatalf("got %v, %v; want %s", got.State, err, tt.want)
			}
		})
	}
}
