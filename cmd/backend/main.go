// Command backend is a stub upstream that replies with its name.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	name := flag.String("name", "backend", "reply text")
	listen := flag.String("listen", ":9000", "address")
	flag.Parse()
	srv := &http.Server{
		Addr:              *listen,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintln(w, *name)
		}),
	}
	log.Fatal(srv.ListenAndServe())
}
