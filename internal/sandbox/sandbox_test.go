package sandbox

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunWithRealWorker(t *testing.T) {
	worker := filepath.Join(t.TempDir(), "worker")
	if out, err := exec.Command("go", "build", "-o", worker, "../../cmd/worker").CombinedOutput(); err != nil {
		t.Fatalf("build worker: %v: %s", err, out)
	}
	route := func(host, extra string) string {
		return `{"routes":[{"hostname":"` + host + `","backends":["http://backend:9000"]` + extra + `}]}`
	}
	tests := []struct {
		name   string
		config string
		pass   bool
		reason string
	}{
		{"good", route("shop.test", `,"quota_per_min":100`), true, "passed"},
		{"tiny quota is not a failure", route("shop.test", `,"quota_per_min":1`), true, "passed"},
		{"bug A", route("shop.test/", `,"quota_per_min":100`), false, "assertion failed"},
		{"bug B", route("shop.test", ""), false, "nil pointer"},
		{"not json", "{", false, "invalid config"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Run(context.Background(), Job{Config: []byte(tt.config)}, worker, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if res.Pass != tt.pass || !strings.Contains(res.Reason, tt.reason) {
				t.Fatalf("got %+v", res)
			}
		})
	}
}

func TestContainerIsIsolated(t *testing.T) {
	args := Docker{Image: "img"}.args("n")
	for _, want := range []string{"--rm", "none", "--read-only", "ALL", "--memory"} {
		if !slices.Contains(args, want) {
			t.Errorf("missing %s in %v", want, args)
		}
	}
}

func TestDockerFailureIsNotAPass(t *testing.T) {
	res, err := Docker{Bin: "/no/such/docker", Image: "img"}.Validate(context.Background(), Job{})
	if err == nil || res.Pass {
		t.Fatalf("got %+v, %v", res, err)
	}
}
