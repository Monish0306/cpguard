package daemon

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newServer(t *testing.T) (*Server, *epochlog.Log) {
	t.Helper()
	l, err := epochlog.Open(filepath.Join(t.TempDir(), "e.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return New(l), l
}

func TestSubmitCodes(t *testing.T) {
	s, _ := newServer(t)
	tests := []struct {
		name    string
		payload string
		want    codes.Code
	}{
		{"not json", "{", codes.InvalidArgument},
		{"accepted", `{"v":1}`, codes.OK},
		{"busy", `{"v":2}`, codes.FailedPrecondition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Submit(context.Background(), &pb.SubmitRequest{Payload: []byte(tt.payload)})
			if got := status.Code(err); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestRecoverMidRolloutFails(t *testing.T) {
	s, l := newServer(t)
	e, err := l.Create([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []pipeline.Event{pipeline.Start, pipeline.ShadowPass} {
		if _, _, err := l.Apply(e.Id, ev, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Recover(); err != nil {
		t.Fatal(err)
	}
	got, err := l.Get(e.Id)
	if err != nil || got.State != pipeline.Failed {
		t.Fatalf("got %v, %v", got, err)
	}
	// FAILED is not proof of a bad config, so it may be submitted again.
	if _, err := l.Create([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}
