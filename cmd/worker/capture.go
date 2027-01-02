package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// capturePrefix marks a captured request on the worker's standard output.
const capturePrefix = "CPGUARD_REQ "

// observed holds names only: no header values, query or body.
type observed struct {
	Method      string   `json:"method"`
	Host        string   `json:"host"`
	Path        string   `json:"path"`
	HeaderNames []string `json:"header_names"`
}

// redactPath hides long path segments, which are often tokens or IDs.
func redactPath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if len(part) > 24 {
			parts[i] = "redacted"
		}
	}
	return strings.Join(parts, "/")
}

// capture writes each request to out before handling it, so the record survives
// a crash that the request causes.
func capture(out io.Writer, next http.Handler) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isProbe(r) {
			next.ServeHTTP(w, r)
			return
		}
		line, err := json.Marshal(observed{
			Method:      r.Method,
			Host:        r.Host,
			Path:        redactPath(r.URL.Path),
			HeaderNames: slices.Sorted(maps.Keys(r.Header)),
		})
		if err == nil {
			mu.Lock()
			_, _ = out.Write([]byte(capturePrefix + string(line) + "\n"))
			mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}
