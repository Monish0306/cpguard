// Package daemon implements epochd's Control service and startup recovery.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxPayload = 1 << 20

// Server serves Control requests from the epoch log.
type Server struct {
	pb.UnimplementedControlServer
	log *epochlog.Log
}

// New returns a Server backed by l.
func New(l *epochlog.Log) *Server { return &Server{log: l} }

func toStatus(err error) error {
	code := codes.Internal
	switch {
	case errors.Is(err, epochlog.ErrBusy), errors.Is(err, epochlog.ErrBlocked):
		code = codes.FailedPrecondition
	case errors.Is(err, epochlog.ErrNotFound):
		code = codes.NotFound
	}
	return status.Error(code, err.Error())
}

// Submit accepts a config. It checks only that it is JSON of a sensible size;
// whether the worker survives it is the sandbox's job.
func (s *Server) Submit(_ context.Context, r *pb.SubmitRequest) (*pb.Epoch, error) {
	if len(r.Payload) > maxPayload || !json.Valid(r.Payload) {
		return nil, status.Error(codes.InvalidArgument, "payload must be JSON of at most 1 MiB")
	}
	e, err := s.log.Create(r.Payload)
	if err != nil {
		return nil, toStatus(err)
	}
	return e, nil
}

// Get returns one epoch.
func (s *Server) Get(_ context.Context, r *pb.GetRequest) (*pb.Epoch, error) {
	e, err := s.log.Get(r.Id)
	if err != nil {
		return nil, toStatus(err)
	}
	return e, nil
}

// List returns recent epochs without their payloads.
func (s *Server) List(_ context.Context, r *pb.ListRequest) (*pb.ListResponse, error) {
	limit := int(r.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	list, err := s.log.List(limit)
	if err != nil {
		return nil, toStatus(err)
	}
	for _, e := range list {
		e.Payload = nil
	}
	return &pb.ListResponse{Epochs: list}, nil
}

// Override unblocks a hash. The name given is logged, not verified.
func (s *Server) Override(_ context.Context, r *pb.OverrideRequest) (*pb.Epoch, error) {
	if r.Sha256 == "" || r.Who == "" || r.Why == "" {
		return nil, status.Error(codes.InvalidArgument, "sha256, who and why are required")
	}
	e, err := s.log.Unblock(r.Sha256, r.Who, r.Why)
	if err != nil {
		return nil, toStatus(err)
	}
	return e, nil
}

// Recover settles whatever was in flight when epochd last stopped.
func (s *Server) Recover() error {
	cur, err := s.log.InFlight()
	if err != nil || cur == nil {
		return err
	}
	e, rb, err := s.log.Apply(cur.Id, pipeline.Recover, "epochd restarted")
	if err != nil {
		return fmt.Errorf("recover: %w", err)
	}
	log.Printf("recovered epoch %d: %s -> %s", e.Id, cur.State, e.State)
	if rb != nil {
		log.Printf("created rollback epoch %d", rb.Id)
	}
	return nil
}

// Simulate is a stand-in until Phases 4 to 6: every step, it moves the epoch in
// flight one event along the successful path.
func (s *Server) Simulate(ctx context.Context, step time.Duration) {
	happy := map[pb.EpochState]pipeline.Event{
		pipeline.Pending:   pipeline.Start,
		pipeline.Shadow:    pipeline.ShadowPass,
		pipeline.Canary:    pipeline.Ack,
		pipeline.Soak:      pipeline.SoakPass,
		pipeline.Promoting: pipeline.AllPass,
	}
	tick := time.NewTicker(step)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		cur, err := s.log.InFlight()
		if err != nil || cur == nil {
			continue
		}
		e, _, err := s.log.Apply(cur.Id, happy[cur.State], "simulated")
		if err != nil {
			log.Printf("simulate: %v", err)
			continue
		}
		log.Printf("simulate: epoch %d %s -> %s", e.Id, cur.State, e.State)
	}
}
