package daemon

import (
	"testing"

	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
)

func TestRecoverStatesAndRollback(t *testing.T) {
	tests := []struct {
		name         string
		events       []pipeline.Event
		want         pb.EpochState
		wantRollback bool
	}{
		{name: "pending recovers to shadow", want: pipeline.Shadow},
		{name: "shadow stays shadow", events: []pipeline.Event{pipeline.Start}, want: pipeline.Shadow},
		{name: "canary fails and rolls back", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass}, want: pipeline.Failed, wantRollback: true},
		{name: "soak fails and rolls back", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass, pipeline.Ack}, want: pipeline.Failed, wantRollback: true},
		{name: "promoting fails and rolls back", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass, pipeline.Ack, pipeline.SoakPass}, want: pipeline.Failed, wantRollback: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, l := newServer(t)
			good, err := l.Create([]byte("known-good"))
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range []pipeline.Event{
				pipeline.Start, pipeline.ShadowPass, pipeline.Ack,
				pipeline.SoakPass, pipeline.AllPass,
			} {
				if _, _, err := l.Apply(good.Id, ev, "test commit"); err != nil {
					t.Fatal(err)
				}
			}

			candidate, err := l.Create([]byte("candidate"))
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range tt.events {
				if _, _, err := l.Apply(candidate.Id, ev, "test setup"); err != nil {
					t.Fatal(err)
				}
			}

			if err := s.Recover(); err != nil {
				t.Fatal(err)
			}
			got, err := l.Get(candidate.Id)
			if err != nil {
				t.Fatal(err)
			}
			if got.Id != candidate.Id || got.State != tt.want {
				t.Fatalf("got epoch ID %d in state %s, want ID %d in state %s", got.Id, got.State, candidate.Id, tt.want)
			}

			list, err := l.List(1)
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantRollback {
				if len(list) != 1 || list[0].Kind != pb.EpochKind_EPOCH_KIND_ROLLBACK || list[0].Id <= candidate.Id || string(list[0].Payload) != "known-good" {
					t.Fatalf("latest epoch = %v, want a newer rollback of the committed config", list)
				}
			} else if len(list) != 1 || list[0].Id != candidate.Id {
				t.Fatalf("latest epoch = %v, want candidate %d and no rollback", list, candidate.Id)
			}
		})
	}
}
