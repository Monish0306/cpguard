package lkg

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCorruptFiles(t *testing.T) {
	tests := []struct {
		name        string
		prepare     func(t *testing.T, s *Store, dir string)
		wantPayload string
		wantNone    bool
	}{
		{
			name: "truncated current uses previous",
			prepare: func(t *testing.T, s *Store, dir string) {
				savePair(t, s)
				if err := os.WriteFile(filepath.Join(dir, currentFile), []byte(`{"epoch":2,"sha256":"`), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantPayload: "previous",
		},
		{
			name: "changed payload with old hash uses previous",
			prepare: func(t *testing.T, s *Store, dir string) {
				savePair(t, s)
				changed := snap(2, "current")
				changed.Payload = []byte("changed")
				data, err := json.Marshal(changed)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, currentFile), data, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantPayload: "previous",
		},
		{
			name: "both snapshots damaged returns ErrNone",
			prepare: func(t *testing.T, s *Store, dir string) {
				for _, name := range []string{currentFile, previousFile} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte("{"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			},
			wantNone: true,
		},
		{
			name: "leftover temporary file is ignored",
			prepare: func(t *testing.T, s *Store, dir string) {
				data, err := json.Marshal(snap(1, "temporary"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, currentFile+".tmp"), data, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantNone: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			tt.prepare(t, s, dir)

			got, err := s.Load()
			if tt.wantNone {
				if !errors.Is(err, ErrNone) {
					t.Fatalf("Load error = %v, want ErrNone", err)
				}
				return
			}
			if err != nil || string(got.Payload) != tt.wantPayload {
				t.Fatalf("Load got payload %q, error %v; want %q", got.Payload, err, tt.wantPayload)
			}
		})
	}
}

func TestMetaDamagedReturnsError(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, metaFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Meta(); err == nil {
		t.Fatal("Meta accepted damaged metadata")
	}
}

func savePair(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Save(snap(1, "previous")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(snap(2, "current")); err != nil {
		t.Fatal(err)
	}
}
