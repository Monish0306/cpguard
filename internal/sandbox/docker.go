package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const containerTimeout = 15 * time.Second

// Docker runs each job in a new container made from the worker's own image.
type Docker struct {
	Bin   string // docker command
	Image string // must contain /sandbox and /worker
}

func (d Docker) args(name string) []string {
	return []string{"run", "--rm", "-i", "--name", name,
		"--network", "none",
		"--memory", "256m", "--cpus", "0.5", "--pids-limit", "64",
		"--read-only", "--tmpfs", "/tmp",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--user", "app",
		d.Image, "/sandbox"}
}

// Validate returns the sandbox's verdict. An error means Docker itself failed,
// which is never treated as a pass.
func (d Docker) Validate(parent context.Context, job Job) (Result, error) {
	input, err := json.Marshal(job)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(parent, containerTimeout)
	defer cancel()

	name := fmt.Sprintf("cpguard-sbx-%d", time.Now().UnixNano())
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, d.Bin, d.args(name)...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		// Killing the client does not stop the container.
		clean, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = exec.CommandContext(clean, d.Bin, "rm", "-f", name).Run()
		return Result{}, fmt.Errorf("sandbox container: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var res Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return Result{}, fmt.Errorf("unreadable sandbox output: %w", err)
	}
	return res, nil
}
