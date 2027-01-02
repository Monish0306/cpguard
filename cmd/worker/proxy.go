package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

type quotaRequest struct {
	route Route
	allow chan bool
}

// allowed counts one request against the route's quota.
// PLANTED BUG B: QuotaPerMin is assumed to be set.
func allowed(used map[string]int, r Route) bool {
	used[r.Hostname]++
	return used[r.Hostname] <= *r.QuotaPerMin
}

// runQuota runs in its own goroutine, so a panic here kills the whole process.
// (net/http would recover a panic raised inside a handler.)
func runQuota(ctx context.Context, requests <-chan quotaRequest) {
	used := map[string]int{}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			clear(used)
		case q := <-requests:
			q.allow <- allowed(used, q.route)
		}
	}
}

func newProxy(ctx context.Context, table map[string]Route) http.Handler {
	requests := make(chan quotaRequest)
	go runQuota(ctx, requests)

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		host := req.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		route, ok := table[host]
		if !ok {
			http.Error(w, "unknown host", http.StatusNotFound)
			return
		}
		probed := isProbe(req)
		req.Header.Del(probeHeader)
		q := quotaRequest{route: route, allow: make(chan bool, 1)}
		if !probed { // probes must not use up a route's quota
			select {
			case requests <- q:
			case <-req.Context().Done():
				return
			}
			if !<-q.allow {
				http.Error(w, "quota exceeded", http.StatusTooManyRequests)
				return
			}
		}
		req.URL.Path, req.URL.RawPath = applyRules(route, req.URL.Path, req.Header), ""
		target, err := url.Parse(route.Backends[0])
		if err != nil {
			http.Error(w, "bad backend", http.StatusBadGateway)
			return
		}
		httputil.NewSingleHostReverseProxy(target).ServeHTTP(w, req)
	})
}
