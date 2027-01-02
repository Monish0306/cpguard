package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	pb "github.com/Monish0306/cpguard/proto"
)

const (
	capturePrefix = "CPGUARD_REQ " // must match cmd/worker
	keepRequests  = 100
)

// Exit reports a worker that stopped on its own.
type Exit struct {
	Gen    int
	Detail string // the panic line, used as the crash signature
}

// Runner runs one worker process at a time.
type Runner interface {
	Start(configPath string) (gen int, err error)
	Stop()
	Ready() bool
	Exits() <-chan Exit
	Recent() []*pb.ObservedRequest
}

// lineWriter calls fn for every complete line written to it.
type lineWriter struct {
	buf []byte
	fn  func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.fn(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
}

// Process is the real Runner.
type Process struct {
	bin, listen string
	out         io.Writer
	exits       chan Exit

	mu     sync.Mutex // guards recent
	recent []*pb.ObservedRequest

	gen  int
	cmd  *exec.Cmd
	done chan struct{}
	stop chan struct{}
}

// NewProcess runs bin serving on listen.
func NewProcess(bin, listen string) *Process {
	return &Process{bin: bin, listen: listen, out: os.Stdout, exits: make(chan Exit, 16)}
}

func (p *Process) record(line string) {
	rest, ok := strings.CutPrefix(line, capturePrefix)
	if !ok {
		fmt.Fprintln(p.out, line)
		return
	}
	var r struct {
		Method      string   `json:"method"`
		Host        string   `json:"host"`
		Path        string   `json:"path"`
		HeaderNames []string `json:"header_names"`
	}
	if json.Unmarshal([]byte(rest), &r) != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recent = append(p.recent, &pb.ObservedRequest{
		Method: r.Method, Host: r.Host, Path: r.Path, HeaderNames: r.HeaderNames,
	})
	if len(p.recent) > keepRequests {
		p.recent = p.recent[1:]
	}
}

// Recent returns the latest captured requests, oldest first.
func (p *Process) Recent() []*pb.ObservedRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.recent)
}

// Exits reports unexpected exits.
func (p *Process) Exits() <-chan Exit { return p.exits }

// Start stops any running worker and starts a new one.
func (p *Process) Start(path string) (int, error) {
	p.Stop()
	p.gen++
	gen := p.gen
	var signature string
	cmd := exec.Command(p.bin, "-config", path, "-listen", p.listen)
	cmd.Stdout = &lineWriter{fn: p.record}
	cmd.Stderr = &lineWriter{fn: func(line string) {
		if signature == "" && (strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:")) {
			signature = line
		}
		fmt.Fprintln(os.Stderr, line)
	}}
	if err := cmd.Start(); err != nil {
		return gen, err
	}
	p.cmd, p.done, p.stop = cmd, make(chan struct{}), make(chan struct{})
	go func(done, stop chan struct{}) {
		err := cmd.Wait() // returns after stdout and stderr are drained
		close(done)
		select {
		case <-stop: // we killed it
			return
		default:
		}
		if signature == "" {
			signature = fmt.Sprint(err)
		}
		p.exits <- Exit{Gen: gen, Detail: signature}
	}(p.done, p.stop)
	return gen, nil
}

// Stop kills the worker and waits for it to exit.
func (p *Process) Stop() {
	if p.cmd == nil {
		return
	}
	close(p.stop)
	_ = p.cmd.Process.Kill()
	<-p.done
	p.cmd = nil
}

// Ready reports whether the worker's port accepts connections.
func (p *Process) Ready() bool {
	addr := p.listen
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
