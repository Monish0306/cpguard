package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"good", `{"routes":[{"hostname":"a.test","backends":["http://b:1"],"quota_per_min":5}]}`, true},
		{"bug A passes static check", `{"routes":[{"hostname":"a.test/","backends":["http://b:1"],"quota_per_min":5}]}`, true},
		{"bug B passes static check", `{"routes":[{"hostname":"a.test","backends":["http://b:1"]}]}`, true},
		{"not json", `{`, false},
		{"no routes", `{"routes":[]}`, false},
		{"bad backend", `{"routes":[{"hostname":"a.test","backends":["nope"]}]}`, false},
		{"unknown field", `{"routez":[]}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseConfig([]byte(tt.in))
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok = %v", err, tt.ok)
			}
		})
	}
}

func TestPlantedBugsPanic(t *testing.T) {
	tests := []struct {
		name string
		run  func()
	}{
		{"bug A", func() { buildTable(Config{Routes: []Route{{Hostname: "a.test/"}}}) }},
		{"bug B", func() { allowed(map[string]int{}, Route{Hostname: "a.test"}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			tt.run()
		})
	}
}

func TestProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer backend.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	one := 1
	h := newProxy(ctx, map[string]Route{
		"a.test": {Hostname: "a.test", Backends: []string{backend.URL}, QuotaPerMin: &one},
	})

	tests := []struct {
		name string
		host string
		want int
	}{
		{"routed", "a.test", http.StatusOK},
		{"over quota", "a.test", http.StatusTooManyRequests},
		{"unknown", "b.test", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("got %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
