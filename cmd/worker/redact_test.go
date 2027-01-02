package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "short segments unchanged", path: "/users/123", want: "/users/123"},
		{name: "long segment redacted", path: "/users/abcdefghijklmnopqrstuvwxyz", want: "/users/redacted"},
		{name: "only long segments redacted", path: "/abcdefghijklmnopqrstuvwxyz/short/ABCDEFGHIJKLMNOPQRSTUVWXYZ", want: "/redacted/short/redacted"},
		{name: "empty path", path: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactPath(tt.path); got != tt.want {
				t.Fatalf("redactPath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestCaptureDoesNotStoreHeaderOrQueryValues(t *testing.T) {
	var out bytes.Buffer
	h := capture(&out, http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodGet, "/resource?access_token=query-secret&key=another-query-secret", nil)
	req.Header.Set("Cookie", "session=cookie-secret")
	req.Header.Set("X-Api-Key", "api-key-secret")
	h.ServeHTTP(httptest.NewRecorder(), req)

	got := out.String()
	for _, secret := range []string{"cookie-secret", "api-key-secret", "query-secret", "another-query-secret"} {
		if strings.Contains(got, secret) {
			t.Errorf("secret %q captured: %s", secret, got)
		}
	}
}
