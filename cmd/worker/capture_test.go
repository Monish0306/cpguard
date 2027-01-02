package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCaptureStoresNoSecrets(t *testing.T) {
	var out bytes.Buffer
	h := capture(&out, http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodGet, "/u/abcdefghijklmnopqrstuvwxyz123?token=s3cret", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	h.ServeHTTP(httptest.NewRecorder(), req)

	got := out.String()
	for _, secret := range []string{"s3cret", "abcdefghij"} {
		if strings.Contains(got, secret) {
			t.Fatalf("secret %q captured: %s", secret, got)
		}
	}
	if !strings.Contains(got, "Authorization") {
		t.Fatalf("header name missing: %s", got)
	}
}
