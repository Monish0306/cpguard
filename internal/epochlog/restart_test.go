package epochlog

import (
	"path/filepath"
	"testing"

	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
)

func TestReopenPreservesEveryNonTerminalState(t *testing.T) {
	tests := []struct {
		name   string
		events []pipeline.Event
		want   pb.EpochState
	}{
		{name: "pending", want: pipeline.Pending},
		{name: "shadow", events: []pipeline.Event{pipeline.Start}, want: pipeline.Shadow},
		{name: "canary", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass}, want: pipeline.Canary},
		{name: "soak", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass, pipeline.Ack}, want: pipeline.Soak},
		{name: "promoting", events: []pipeline.Event{pipeline.Start, pipeline.ShadowPass, pipeline.Ack, pipeline.SoakPass}, want: pipeline.Promoting},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "epochs.db")
			l := open(t, path)
			e, err := l.Create([]byte("config"))
			if err != nil {
				t.Fatal(err)
			}
			apply(t, l, e.Id, tt.events...)

			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = reopened.Close() })

			got, err := reopened.Get(e.Id)
			if err != nil {
				t.Fatal(err)
			}
			if got.Id != e.Id || got.State != tt.want {
				t.Fatalf("got epoch ID %d in state %s, want ID %d in state %s", got.Id, got.State, e.Id, tt.want)
			}
		})
	}
}
