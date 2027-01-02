// Command agent supervises one region's worker.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Monish0306/cpguard/internal/agent"
)

func main() {
	region := flag.String("region", "canary", "region name")
	daemon := flag.String("daemon", "127.0.0.1:7070", "epochd address")
	worker := flag.String("worker", "/worker", "worker binary")
	listen := flag.String("listen", ":8080", "worker data address")
	health := flag.String("health", ":9090", "agent health address")
	dir := flag.String("state", "/var/lib/cpguard", "LKG directory")
	boot := flag.String("bootstrap", "/bootstrap.json", "first LKG, used once")
	flag.Parse()

	data, err := os.ReadFile(*boot)
	if err != nil {
		log.Fatal(err)
	}
	a, err := agent.New(*region, *dir, agent.NewProcess(*worker, *listen), data)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		restarts, epoch := a.Status()
		fmt.Fprintf(w, "ok restarts=%d epoch=%d\n", restarts, epoch)
	})
	srv := &http.Server{Addr: *health, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Printf("health server: %v", err)
		}
	}()

	go func() {
		if err := a.Connect(ctx, *daemon); err != nil {
			log.Printf("connect: %v", err)
		}
	}()
	a.Run(ctx)
	_ = srv.Close()
}
