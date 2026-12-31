// Command epochctl talks to epochd.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const usage = "usage: epochctl [-addr host:port] submit FILE | get ID | list | override SHA256 WHO WHY"

func show(e *pb.Epoch) {
	fmt.Printf("%-4d %-9s %-10s %.12s  %s\n", e.Id,
		strings.TrimPrefix(e.Kind.String(), "EPOCH_KIND_"),
		strings.TrimPrefix(e.State.String(), "EPOCH_STATE_"),
		e.Sha256, e.Reason)
}

func run(ctx context.Context, c pb.ControlClient, args []string) error {
	var e *pb.Epoch
	var err error
	switch {
	case len(args) == 2 && args[0] == "submit":
		data, readErr := os.ReadFile(args[1])
		if readErr != nil {
			return readErr
		}
		e, err = c.Submit(ctx, &pb.SubmitRequest{Payload: data})
	case len(args) == 2 && args[0] == "get":
		id, parseErr := strconv.ParseUint(args[1], 10, 64)
		if parseErr != nil {
			return parseErr
		}
		e, err = c.Get(ctx, &pb.GetRequest{Id: id})
	case len(args) == 4 && args[0] == "override":
		e, err = c.Override(ctx, &pb.OverrideRequest{Sha256: args[1], Who: args[2], Why: args[3]})
	case len(args) == 1 && args[0] == "list":
		resp, listErr := c.List(ctx, &pb.ListRequest{})
		if listErr != nil {
			return listErr
		}
		for _, item := range resp.Epochs {
			show(item)
		}
		return nil
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	show(e)
	return nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7070", "epochd address")
	flag.Parse()

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err == nil {
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = run(ctx, pb.NewControlClient(conn), flag.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
