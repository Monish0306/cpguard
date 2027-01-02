package lkg

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func snap(epoch uint64, body string) Snapshot {
	return Snapshot{Epoch: epoch, SHA256: Hash([]byte(body)), Payload: []byte(body)}
}

func TestCorruptCurrentUsesPrevious(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !errors.Is(err, ErrNone) {
		t.Fatalf("empty store: %v", err)
	}
	for i, body := range []string{"one", "two", "two"} {
		if err := s.Save(snap(uint64(i+1), body)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Load()
	if err != nil || string(got.Payload) != "two" {
		t.Fatalf("got %q, %v", got.Payload, err)
	}
	if err := os.WriteFile(filepath.Join(dir, currentFile), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = s.Load()
	if err != nil || string(got.Payload) != "one" {
		t.Fatalf("got %q, %v; want the previous config", got.Payload, err)
	}
}

func TestSaveRefusesWrongHash(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bad := snap(1, "one")
	bad.Payload = []byte("changed")
	if err := s.Save(bad); err == nil {
		t.Fatal("want an error")
	}
}
