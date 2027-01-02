package main

import (
	"net/http"
	"strings"
)

// applyRules returns the path to forward. It runs in its own goroutine, so a
// panic kills the process instead of being recovered by net/http.
func applyRules(route Route, path string, header http.Header) string {
	out := make(chan string, 1)
	go func() {
		// PLANTED BUG E: the trace counter map is never created.
		if route.Trace && header.Get("X-Debug-Trace") != "" {
			var traced map[string]int
			traced[route.Hostname]++
		}
		// PLANTED BUG D: "/api" matches the prefix "/api/" but is shorter than it.
		prefix := route.StripPrefix
		if prefix != "" && strings.HasPrefix(path, strings.TrimSuffix(prefix, "/")) {
			out <- "/" + path[len(prefix):]
			return
		}
		out <- path
	}()
	return <-out
}
