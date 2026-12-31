// Command epochd is the control daemon.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Monish0306/cpguard/internal/daemon"
	"github.com/Monish0306/cpguard/internal/epochlog"
	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc"
)

func main() {
	// Loopback only: there is no authentication yet.
	listen := flag.String("listen", "127.0.0.1:7070", "gRPC address")
	path := flag.String("db", "data/epochd.db", "epoch log file")
	simulate := flag.Duration("simulate", 0, "advance rollouts on their own, one step per interval")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*path), 0o700); err != nil {
		log.Fatal(err)
	}
	store, err := epochlog.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	srv := daemon.New(store)
	if err := srv.Recover(); err != nil {
		log.Fatal(err)
	}
	lis, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *simulate > 0 {
		go srv.Simulate(ctx, *simulate)
	}
	g := grpc.NewServer()
	pb.RegisterControlServer(g, srv)
	go func() {
		<-ctx.Done()
		g.GracefulStop()
	}()

	log.Printf("epochd listening on %s", *listen)
	if err := g.Serve(lis); err != nil {
		log.Printf("serve: %v", err)
	}
}
