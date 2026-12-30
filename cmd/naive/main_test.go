package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestFileHash(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	tests := []struct {
		name      string
		left      string
		right     string
		wantEqual bool
	}{
		{name: "same content", left: write("same-a", "config"), right: write("same-b", "config"), wantEqual: true},
		{name: "different content", left: write("different-a", "config-a"), right: write("different-b", "config-b"), wantEqual: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if equal := fileHash(tt.left) == fileHash(tt.right); equal != tt.wantEqual {
				t.Fatalf("hash equality = %v, want %v", equal, tt.wantEqual)
			}
		})
	}

	t.Run("missing file is zero hash", func(t *testing.T) {
		if got := fileHash(filepath.Join(dir, "missing")); got != ([32]byte{}) {
			t.Fatalf("got %x, want zero hash", got)
		}
	})
}

func TestSuperviseRestartsFailingWorker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test worker is a POSIX shell script")
	}
	bin := filepath.Join(t.TempDir(), "fail-worker")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "config")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var restarts atomic.Int64
	done := make(chan struct{})
	go func() {
		supervise(ctx, bin, config, ":0", &restarts)
		close(done)
	}()

	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for restarts.Load() == 0 {
		select {
		case <-ticker.C:
		case <-deadline.C:
			cancel()
			<-done
			t.Fatal("restart counter did not rise before timeout")
		case <-done:
			t.Fatal("supervise returned before restarting the worker")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("supervise did not return after cancellation")
	}
}

func TestSuperviseReturnsAfterCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test worker is a POSIX shell script")
	}
	bin := filepath.Join(t.TempDir(), "waiting-worker")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 2\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "config")

	ctx, cancel := context.WithCancel(context.Background())
	var restarts atomic.Int64
	done := make(chan struct{})
	go func() {
		supervise(ctx, bin, config, ":0", &restarts)
		close(done)
	}()
	time.AfterFunc(100*time.Millisecond, cancel)
	defer cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("supervise did not return after context cancellation")
	}
}
