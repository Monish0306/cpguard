// Package lkg keeps an agent's last-known-good configs on disk: the current one
// and the one before it. Only committed configs are ever written here.
package lkg

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const (
	currentFile  = "current.json"
	previousFile = "previous.json"
	metaFile     = "meta.json"
)

// ErrNone means no readable, intact snapshot exists.
var ErrNone = errors.New("no usable last-known-good config")

// Snapshot is one committed config.
type Snapshot struct {
	Epoch   uint64 `json:"epoch"`
	SHA256  string `json:"sha256"`
	Payload []byte `json:"payload"`
}

// Meta is what the agent must remember across restarts.
type Meta struct {
	HighestEpoch uint64   `json:"highest_epoch"`
	HighestSHA   string   `json:"highest_sha"`
	Bad          []string `json:"bad"` // committed hashes that crash-looped here
}

// IsBad reports whether sum crash-looped on this agent.
func (m Meta) IsBad(sum string) bool { return slices.Contains(m.Bad, sum) }

// Hash returns the hex SHA-256 of a payload.
func Hash(p []byte) string {
	sum := sha256.Sum256(p)
	return hex.EncodeToString(sum[:])
}

// Store is a directory of snapshots. It is not safe for concurrent use.
type Store struct{ dir string }

// Open creates the directory if needed.
func Open(dir string) (*Store, error) {
	return &Store{dir: dir}, os.MkdirAll(dir, 0o700)
}

// WriteAtomic replaces path so that a reader sees the old or new file, never part.
func WriteAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Store) read(name string) (Snapshot, error) {
	var snap Snapshot
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return snap, err
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return snap, fmt.Errorf("%s: %w", name, err)
	}
	if Hash(snap.Payload) != snap.SHA256 {
		return snap, fmt.Errorf("%s: hash mismatch", name)
	}
	return snap, nil
}

func (s *Store) write(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(s.dir, name), data)
}

// Load returns the current snapshot, or the previous one if current is damaged.
func (s *Store) Load() (Snapshot, error) {
	if snap, err := s.read(currentFile); err == nil {
		return snap, nil
	}
	if snap, err := s.read(previousFile); err == nil {
		return snap, nil
	}
	return Snapshot{}, ErrNone
}

// Save makes snap current and keeps the old current as previous. Saving the
// same content again does not overwrite previous, so a fallback stays distinct.
func (s *Store) Save(snap Snapshot) error {
	if Hash(snap.Payload) != snap.SHA256 {
		return errors.New("refusing to save: hash mismatch")
	}
	if cur, err := s.read(currentFile); err == nil && cur.SHA256 != snap.SHA256 {
		if err := s.write(previousFile, cur); err != nil {
			return err
		}
	}
	return s.write(currentFile, snap)
}

// Fallback makes the previous snapshot current and returns it.
func (s *Store) Fallback() (Snapshot, error) {
	prev, err := s.read(previousFile)
	if err != nil {
		return Snapshot{}, ErrNone
	}
	return prev, s.write(currentFile, prev)
}

// Meta returns the stored metadata; a missing file gives the zero value.
func (s *Store) Meta() (Meta, error) {
	var m Meta
	data, err := os.ReadFile(filepath.Join(s.dir, metaFile))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(data, &m)
}

// SaveMeta stores m.
func (s *Store) SaveMeta(m Meta) error { return s.write(metaFile, m) }
