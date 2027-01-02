// Command sandbox runs one validation job inside a disposable container.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/Monish0306/cpguard/internal/sandbox"
)

func main() {
	worker := flag.String("worker", "/worker", "worker binary")
	dir := flag.String("dir", "/tmp", "writable directory")
	flag.Parse()

	var job sandbox.Job
	if err := json.NewDecoder(os.Stdin).Decode(&job); err != nil {
		log.Fatalf("read job: %v", err)
	}
	res, err := sandbox.Run(context.Background(), job, *worker, *dir)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		log.Fatal(err)
	}
}
