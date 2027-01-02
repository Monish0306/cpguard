// Command worker is the data plane: a small reverse proxy with planted bugs.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	path := flag.String("config", "config.json", "routing config file")
	listen := flag.String("listen", ":8080", "data plane address")
	flag.Parse()

	data, err := os.ReadFile(*path)
	if err != nil {
		log.Fatalf("read config: %v", err)
	}
	cfg, err := parseConfig(data)
	if err != nil {
		log.Fatalf("invalid config: %v", err)
	}
	// The port is bound only after the table is built.
	table := buildTable(cfg)

	srv := &http.Server{
		Addr:              *listen,
		Handler:           capture(os.Stdout, newProxy(context.Background(), table)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("worker listening on %s with %d routes", *listen, len(table))
	log.Fatal(srv.ListenAndServe())
}
