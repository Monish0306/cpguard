package agent

import (
	"context"
	"log"
	"math/rand/v2"
	"time"

	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Connect keeps one stream to epochd open, reconnecting until ctx ends.
func (a *Agent) Connect(ctx context.Context, addr string) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	client := pb.NewPropagationClient(conn)
	for ctx.Err() == nil {
		if err := a.session(ctx, client); err != nil && ctx.Err() == nil {
			log.Printf("epochd stream: %v", err)
		}
		conn.ResetConnectBackoff()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second + rand.N(time.Second)): // jitter
		}
	}
	return nil
}

func (a *Agent) session(parent context.Context, client pb.PropagationClient) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stream, err := client.Connect(ctx)
	if err != nil {
		return err
	}
	reply := make(chan *pb.Register, 1)
	select {
	case a.register <- reply:
	case <-ctx.Done():
		return ctx.Err()
	}
	first := &pb.AgentMessage{Body: &pb.AgentMessage_Register{Register: <-reply}}
	if err := stream.Send(first); err != nil {
		return err
	}

	failed := make(chan error, 1)
	go func() {
		for {
			m, err := stream.Recv()
			if err != nil {
				failed <- err
				return
			}
			select {
			case a.inbox <- m:
			case <-ctx.Done():
				return
			}
		}
	}()

	beat := time.NewTicker(5 * time.Second)
	defer beat.Stop()
	for {
		var m *pb.AgentMessage
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return err
		case m = <-a.out:
		case <-beat.C:
			m = &pb.AgentMessage{Body: &pb.AgentMessage_Heartbeat{Heartbeat: &pb.Heartbeat{
				ActiveEpoch: a.epoch.Load(), WorkerHealthy: a.runner.Ready()}}}
		}
		if err := stream.Send(m); err != nil {
			return err
		}
	}
}
