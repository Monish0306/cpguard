package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/pipeline"
	"github.com/Monish0306/cpguard/internal/sandbox"
	pb "github.com/Monish0306/cpguard/proto"
)

type fakeValidator struct {
	res sandbox.Result
	err error
}

func (f fakeValidator) Validate(context.Context, sandbox.Job) (sandbox.Result, error) {
	return f.res, f.err
}

func TestSandboxVerdictDecidesNextState(t *testing.T) {
	tests := []struct {
		name string
		v    fakeValidator
		want pb.EpochState
	}{
		{"pass", fakeValidator{res: sandbox.Result{Pass: true}}, pipeline.Canary},
		{"bad config", fakeValidator{res: sandbox.Result{Reason: "panic"}}, pipeline.Rejected},
		{"docker down", fakeValidator{err: errors.New("no docker")}, pipeline.Failed},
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
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			c := NewCoordinator(l, []string{"canary"}, time.Second, tt.v)
			c.step(ctx, time.Now()) // PENDING -> SHADOW
			c.step(ctx, time.Now()) // starts the sandbox
			select {
			case v := <-c.verdicts:
				c.onVerdict(v)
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
