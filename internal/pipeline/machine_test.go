package pipeline

import (
	"testing"

	pb "github.com/Monish0306/cpguard/proto"
)

var events = []Event{Start, ShadowPass, ShadowFail, Ack, Nack, Crash, AckTimeout,
	InfraError, SoakPass, BreakerTrip, RegionPass, AllPass, Recover}

func TestNext(t *testing.T) {
	change := pb.EpochKind_EPOCH_KIND_CHANGE
	back := pb.EpochKind_EPOCH_KIND_ROLLBACK
	tests := []struct {
		name string
		kind pb.EpochKind
		from pb.EpochState
		ev   Event
		want pb.EpochState
		ok   bool
	}{
		{"start", change, Pending, Start, Shadow, true},
		{"sandbox rejects", change, Shadow, ShadowFail, Rejected, true},
		{"canary crash", change, Canary, Crash, Poisoned, true},
		{"silence is not success", change, Canary, AckTimeout, Failed, true},
		{"breaker", change, Soak, BreakerTrip, Poisoned, true},
		{"commit", change, Promoting, AllPass, Committed, true},
		{"restart mid-rollout", change, Soak, Recover, Failed, true},
		{"restart before rollout", change, Shadow, Recover, Shadow, true},
		{"cannot skip canary", change, Shadow, AllPass, Shadow, false},
		{"rollback skips sandbox", back, Pending, Start, Promoting, true},
		{"rollback retries", back, Promoting, Nack, Promoting, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Next(tt.kind, tt.from, tt.ev)
			if (err == nil) != tt.ok || got != tt.want {
				t.Fatalf("got %s, %v; want %s, ok=%v", got, err, tt.want, tt.ok)
			}
		})
	}
}

func TestTerminalStatesNeverChange(t *testing.T) {
	for _, s := range []pb.EpochState{Committed, Rejected, Poisoned, Failed} {
		for _, ev := range events {
			for _, k := range []pb.EpochKind{pb.EpochKind_EPOCH_KIND_CHANGE, pb.EpochKind_EPOCH_KIND_ROLLBACK} {
				if _, err := Next(k, s, ev); err == nil {
					t.Errorf("%s accepted %s", s, ev)
				}
			}
		}
	}
}

func TestNeedsRollback(t *testing.T) {
	if NeedsRollback(Shadow, Failed) {
		t.Error("no region has the candidate during SHADOW")
	}
	if !NeedsRollback(Canary, Poisoned) || !NeedsRollback(Promoting, Failed) {
		t.Error("a region may hold the candidate")
	}
}
