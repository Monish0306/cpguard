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
	"strings"
	"syscall"
	"time"

	"github.com/Monish0306/cpguard/internal/daemon"
	"github.com/Monish0306/cpguard/internal/epochlog"
	"github.com/Monish0306/cpguard/internal/probe"
	"github.com/Monish0306/cpguard/internal/sandbox"
	pb "github.com/Monish0306/cpguard/proto"
	"google.golang.org/grpc"
)

func main() {
	// Loopback by default: there is no authentication yet.
	listen := flag.String("listen", "127.0.0.1:7070", "gRPC address")
	path := flag.String("db", "data/epochd.db", "epoch log file")
	regions := flag.String("regions", "canary,region-b,region-c", "region names, canary first")
	observe := flag.Duration("observe", 30*time.Second, "how long to watch each region")
	window := flag.Duration("window", 3*time.Second, "breaker window")
	targets := flag.String("probe", "canary=http://canary:8080,region-b=http://region-b:8080,region-c=http://region-c:8080", "region=URL list")
	image := flag.String("sandbox-image", "cpguard-agents", "image that holds /sandbox and /worker")
	docker := flag.String("docker", "docker", "docker command")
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
	urls := map[string]string{}
	for _, pair := range strings.Split(*targets, ",") {
		if region, url, ok := strings.Cut(pair, "="); ok {
			urls[region] = url
		}
	}
	prober := probe.Prober{Rate: 20, Duration: *observe, Window: *window, Token: os.Getenv("CPGUARD_PROBE_TOKEN")}
	coord := daemon.NewCoordinator(store, strings.Split(*regions, ","),
		sandbox.Docker{Bin: *docker, Image: *image}, prober, urls)
	g := grpc.NewServer()
	pb.RegisterControlServer(g, srv)
	pb.RegisterPropagationServer(g, coord)
	done := make(chan struct{})
	go func() {
		coord.Run(ctx)
		close(done)
	}()
	go func() {
		<-ctx.Done()
		g.Stop() // agent streams never end by themselves
	}()

	log.Printf("epochd listening on %s", *listen)
	if err := g.Serve(lis); err != nil {
		log.Printf("serve: %v", err)
	}
	cancel()
	<-done // do not close the log while the coordinator is using it
}
