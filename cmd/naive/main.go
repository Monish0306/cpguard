// Command naive is the baseline supervisor that cpguard will replace. It replays
// whatever config is on disk, and its own health check says nothing about the worker.
package main

import (
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

func fileHash(path string) [32]byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(data)
}

func supervise(ctx context.Context, bin, path, listen string, restarts *atomic.Int64) {
	for ctx.Err() == nil {
		seen := fileHash(path)
		child, stop := context.WithCancel(ctx)
		cmd := exec.CommandContext(child, bin, "-config", path, "-listen", listen)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			log.Printf("start worker: %v", err)
			stop()
			time.Sleep(time.Second)
			continue
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		tick := time.NewTicker(500 * time.Millisecond)
	watch:
		for {
			select {
			case err := <-done:
				if ctx.Err() == nil {
					n := restarts.Add(1)
					log.Printf("worker died (%v), restart %d replaying the same config", err, n)
					time.Sleep(time.Second)
				}
				break watch
			case <-tick.C:
				if fileHash(path) != seen {
					log.Println("config changed, restarting worker")
					stop()
					<-done
					break watch
				}
			}
		}
		tick.Stop()
		stop()
	}
}

func main() {
	bin := flag.String("worker", "/worker", "worker binary")
	path := flag.String("config", "/run/cpguard/config.json", "config file")
	listen := flag.String("listen", ":8080", "worker data address")
	health := flag.String("health", ":9090", "parent health address")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var restarts atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "ok restarts=%d\n", restarts.Load())
	})
	srv := &http.Server{Addr: *health, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("health server: %v", err)
		}
	}()

	supervise(ctx, *bin, *path, *listen, &restarts)
	_ = srv.Close()
}
