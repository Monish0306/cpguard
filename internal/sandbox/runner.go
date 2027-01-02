package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	stubReply    = "cpguard-stub"
	startTimeout = 5 * time.Second
	runTimeout   = 10 * time.Second
)

// rewrite points every backend at the stub, because the sandbox has no network.
// It returns the hostnames to test. Anything it cannot read is left unchanged so
// that the worker itself judges it.
func rewrite(config []byte, stub string) ([]byte, []string) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(config))
	dec.UseNumber()
	if dec.Decode(&doc) != nil {
		return config, nil
	}
	routes, _ := doc["routes"].([]any)
	var hosts []string
	for _, item := range routes {
		route, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if h, ok := route["hostname"].(string); ok {
			hosts = append(hosts, h)
		}
		if list, ok := route["backends"].([]any); ok {
			for i := range list {
				list[i] = stub
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return config, hosts
	}
	return out, hosts
}

func freeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

// panicLine picks the most useful line from the worker's error output.
func panicLine(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for _, l := range lines {
		if strings.HasPrefix(l, "panic:") || strings.HasPrefix(l, "fatal error:") {
			return l
		}
	}
	return lines[len(lines)-1]
}

func send(ctx context.Context, client *http.Client, addr, host string, p Probe) error {
	req, err := http.NewRequestWithContext(ctx, p.Method, "http://"+addr+p.Path, nil)
	if err != nil {
		return err
	}
	req.Host = host
	for _, name := range p.HeaderNames {
		switch http.CanonicalHeaderKey(name) {
		case "Host", "Content-Length", "Transfer-Encoding", "Connection":
		default:
			req.Header.Set(name, "1") // only names were captured
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return err
	}
	// A 429 means the worker enforced its quota, which is correct behaviour.
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), stubReply) {
		return fmt.Errorf("status %d, want 200 from the stub backend", resp.StatusCode)
	}
	return nil
}

// Run executes a job with the worker binary. A returned error means no verdict
// could be reached; a bad config is a Result with Pass false.
func Run(parent context.Context, job Job, worker, workDir string) (Result, error) {
	ctx, cancel := context.WithTimeout(parent, runTimeout)
	defer cancel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Result{}, err
	}
	stub := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, stubReply)
		}),
	}
	go func() { _ = stub.Serve(lis) }()
	defer stub.Close()

	config, hosts := rewrite(job.Config, "http://"+lis.Addr().String())
	path := filepath.Join(workDir, "candidate.json")
	if err := os.WriteFile(path, config, 0o600); err != nil {
		return Result{}, err
	}
	addr, err := freeAddr()
	if err != nil {
		return Result{}, err
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, worker, "-config", path, "-listen", addr)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	defer func() {
		_ = cmd.Process.Kill()
		<-exited
	}()
	// crashed is only called after exited is closed, so stderr is complete.
	crashed := func(during string) Result {
		return Result{Reason: fmt.Sprintf("worker crashed %s: %s", during, panicLine(stderr.String()))}
	}

	deadline := time.After(startTimeout)
	for ready := false; !ready; {
		select {
		case <-exited:
			return crashed("while loading"), nil
		case <-deadline:
			return Result{Reason: "worker did not start listening"}, nil
		case <-time.After(50 * time.Millisecond):
			if conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
				conn.Close()
				ready = true
			}
		}
	}

	client := &http.Client{Timeout: time.Second}
	probes := append(append([]Probe{}, fixedProbes...), job.Extra...)
	for _, host := range hosts {
		for _, p := range probes {
			if err := send(ctx, client, addr, host, p); err != nil {
				during := fmt.Sprintf("on test %q for %s", p.Name, host)
				select {
				case <-exited:
					return crashed(during), nil
				case <-time.After(500 * time.Millisecond):
					return Result{Reason: fmt.Sprintf("failed %s: %v", during, err)}, nil
				}
			}
		}
	}
	select {
	case <-exited:
		return crashed("after the tests"), nil
	case <-time.After(200 * time.Millisecond):
	}
	if ctx.Err() != nil {
		return Result{}, errors.New("sandbox run timed out")
	}
	return Result{Pass: true, Reason: fmt.Sprintf("%d routes passed %d tests each", len(hosts), len(probes))}, nil
}
