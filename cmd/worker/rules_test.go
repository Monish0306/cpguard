package main

import (
	"net/http"
	"testing"
)

func TestApplyRules(t *testing.T) {
	route := Route{Hostname: "a.test", StripPrefix: "/api/"}
	tests := []struct{ name, in, want string }{
		{"strips", "/api/items", "/items"},
		{"other path", "/", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := applyRules(route, tt.in, http.Header{}); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
