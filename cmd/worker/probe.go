package main

import (
	"crypto/subtle"
	"net/http"
	"os"
)

const probeHeader = "X-Cpguard-Probe"

// isProbe reports whether r carries the shared probe token.
func isProbe(r *http.Request) bool {
	token := os.Getenv("CPGUARD_PROBE_TOKEN")
	return token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(probeHeader)), []byte(token)) == 1
}
