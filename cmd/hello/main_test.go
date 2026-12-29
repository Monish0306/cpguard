package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler(t *testing.T) {
	tests := []struct {
		name string
		path string
		want int
		body string
	}{
		{"health", "/healthz", http.StatusOK, "ok\n"},
		{"version", "/version", http.StatusOK, "0.0.1\n"},
		{"unknown", "/nope", http.StatusNotFound, "404 page not found\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.want {
				t.Fatalf("got %d, want %d", rec.Code, tt.want)
			}
			if rec.Body.String() != tt.body {
				t.Fatalf("got body %q, want %q", rec.Body.String(), tt.body)
			}
		})
	}
}
