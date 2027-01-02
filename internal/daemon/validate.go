package daemon

import (
	"context"
	"log"
	"time"

	"github.com/Monish0306/cpguard/internal/pipeline"
	"github.com/Monish0306/cpguard/internal/sandbox"
	pb "github.com/Monish0306/cpguard/proto"
)

const validateAttempts = 3

// Validator judges a candidate before any region sees it.
type Validator interface {
	Validate(context.Context, sandbox.Job) (sandbox.Result, error)
}

type verdict struct {
	id  uint64
	res sandbox.Result
	err error
}

// startValidation runs the sandbox in the background, so agent messages keep
// being handled while it works.
func (c *Coordinator) startValidation(ctx context.Context, e *pb.Epoch) {
	if c.validating == e.Id {
		return
	}
	c.validating = e.Id
	job := sandbox.Job{Config: e.Payload}
	go func() {
		v := verdict{id: e.Id}
		for attempt := 1; attempt <= validateAttempts; attempt++ {
			if v.res, v.err = c.validator.Validate(ctx, job); v.err == nil {
				break
			}
			log.Printf("sandbox attempt %d for epoch %d: %v", attempt, e.Id, v.err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
		select {
		case c.verdicts <- v:
		case <-ctx.Done():
		}
	}()
}

func (c *Coordinator) onVerdict(v verdict) {
	switch {
	case v.err != nil:
		c.apply(v.id, pipeline.InfraError, "sandbox unavailable: "+v.err.Error())
	case v.res.Pass:
		c.apply(v.id, pipeline.ShadowPass, "sandbox: "+v.res.Reason)
	default:
		c.apply(v.id, pipeline.ShadowFail, "sandbox: "+v.res.Reason)
	}
}
