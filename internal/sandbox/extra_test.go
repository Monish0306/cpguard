package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRewrite(t *testing.T) {
	const stub = "http://127.0.0.1:1234"
	tests := []struct {
		name      string
		config    []byte
		wantHosts []string
		wantSame  bool
	}{
		{
			name:      "replace every backend and preserve unknown fields",
			config:    []byte(`{"unknown_field":{"keep":true},"routes":[{"hostname":"one.test","backends":["http://a:1","http://b:2"],"unknown_route":"kept"},{"hostname":"two.test","backends":["http://c:3"]}]}`),
			wantHosts: []string{"one.test", "two.test"},
		},
		{name: "bad JSON is unchanged", config: []byte(`{"routes":[`), wantSame: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, hosts := rewrite(tt.config, stub)
			if tt.wantSame {
				if !bytes.Equal(got, tt.config) || hosts != nil {
					t.Fatalf("rewrite got %q and hosts %v, want unchanged input and no hosts", got, hosts)
				}
				return
			}
			if len(hosts) != len(tt.wantHosts) {
				t.Fatalf("hosts = %v, want %v", hosts, tt.wantHosts)
			}
			for i := range hosts {
				if hosts[i] != tt.wantHosts[i] {
					t.Fatalf("hosts = %v, want %v", hosts, tt.wantHosts)
				}
			}

			var doc map[string]any
			if err := json.Unmarshal(got, &doc); err != nil {
				t.Fatalf("rewritten config is invalid JSON: %v", err)
			}
			if unknown, ok := doc["unknown_field"].(map[string]any); !ok || unknown["keep"] != true {
				t.Fatalf("unknown top-level field was not preserved: %#v", doc["unknown_field"])
			}
			routes, ok := doc["routes"].([]any)
			if !ok {
				t.Fatalf("routes have unexpected type %T", doc["routes"])
			}
			for i, raw := range routes {
				route, ok := raw.(map[string]any)
				if !ok {
					t.Fatalf("route %d has unexpected type %T", i, raw)
				}
				backends, ok := route["backends"].([]any)
				if !ok || len(backends) == 0 {
					t.Fatalf("route %d backends have unexpected value %#v", i, route["backends"])
				}
				for _, backend := range backends {
					if backend != stub {
						t.Errorf("route %d backend = %v, want %q", i, backend, stub)
					}
				}
				if i == 0 && route["unknown_route"] != "kept" {
					t.Errorf("unknown route field was not preserved: %#v", route["unknown_route"])
				}
			}
		})
	}
}

func TestPanicLine(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   string
	}{
		{name: "panic line", stderr: "worker output\npanic: assertion failed\nstack trace", want: "panic: assertion failed"},
		{name: "fatal error line", stderr: "worker output\nfatal error: concurrent map writes\nstack trace", want: "fatal error: concurrent map writes"},
		{name: "last line fallback", stderr: "worker output\nlast useful line\n", want: "last useful line"},
		{name: "empty output", stderr: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := panicLine(tt.stderr); got != tt.want {
				t.Fatalf("panicLine(%q) = %q, want %q", tt.stderr, got, tt.want)
			}
		})
	}
}

func TestDockerValidateWithShellScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test Docker binary is a POSIX shell script")
	}
	tests := []struct {
		name       string
		script     string
		wantPass   bool
		wantReason string
		wantError  string
	}{
		{
			name:       "valid JSON verdict",
			script:     "#!/bin/sh\nprintf '%s\\n' '{\"pass\":true,\"reason\":\"ok\"}'\n",
			wantPass:   true,
			wantReason: "ok",
		},
		{
			name:      "unreadable output",
			script:    "#!/bin/sh\nprintf 'not-json\\n'\n",
			wantError: "unreadable sandbox output",
		},
		{
			name:      "non-zero exit",
			script:    "#!/bin/sh\nif [ \"$1\" = \"rm\" ]; then exit 0; fi\nexit 7\n",
			wantError: "sandbox container",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "fake-docker")
			if err := os.WriteFile(bin, []byte(tt.script), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(bin, 0o755); err != nil {
				t.Fatal(err)
			}

			got, err := (Docker{Bin: bin, Image: "test-image"}).Validate(context.Background(), Job{Config: []byte(`{}`)})
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("Validate error = %v, want error containing %q", err, tt.wantError)
				}
				if got.Pass {
					t.Fatalf("Validate returned pass with error: %+v", got)
				}
				return
			}
			if err != nil || got.Pass != tt.wantPass || got.Reason != tt.wantReason {
				t.Fatalf("Validate = %+v, %v; want pass=%v reason=%q", got, err, tt.wantPass, tt.wantReason)
			}
		})
	}
}
