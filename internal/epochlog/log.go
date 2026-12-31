// Package epochlog is the durable history of epochs, stored in bbolt. Each
// method is one transaction, so a crash never leaves a half-made change.
package epochlog

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/Monish0306/cpguard/internal/pipeline"
	pb "github.com/Monish0306/cpguard/proto"
	bolt "go.etcd.io/bbolt"
	"google.golang.org/protobuf/proto"
)

var (
	ErrBusy     = errors.New("another rollout is in flight")
	ErrBlocked  = errors.New("this config was proven bad")
	ErrNotFound = errors.New("not found")
)

var (
	epochs  = []byte("epochs")  // id -> Epoch
	blocked = []byte("blocked") // sha256 -> id of the epoch that proved it bad
	audit   = []byte("audit")   // sequence -> text line
)

// Log is safe for concurrent use.
type Log struct{ db *bolt.DB }

// Open opens or creates the log. Only one process can hold it.
func Open(path string) (*Log, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{epochs, blocked, audit} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Log{db: db}, nil
}

// Close releases the file.
func (l *Log) Close() error { return l.db.Close() }

func key(n uint64) []byte { return binary.BigEndian.AppendUint64(nil, n) }

func decode(data []byte) (*pb.Epoch, error) {
	e := &pb.Epoch{}
	return e, proto.Unmarshal(data, e)
}

func put(tx *bolt.Tx, e *pb.Epoch) error {
	data, err := proto.Marshal(e)
	if err != nil {
		return err
	}
	return tx.Bucket(epochs).Put(key(e.Id), data)
}

func note(tx *bolt.Tx, format string, args ...any) error {
	b := tx.Bucket(audit)
	n, err := b.NextSequence()
	if err != nil {
		return err
	}
	line := time.Now().UTC().Format(time.RFC3339Nano) + " " + fmt.Sprintf(format, args...)
	return b.Put(key(n), []byte(line))
}

// last returns the newest epoch, or nil if the log is empty.
func last(tx *bolt.Tx) (*pb.Epoch, error) {
	k, v := tx.Bucket(epochs).Cursor().Last()
	if k == nil {
		return nil, nil
	}
	return decode(v)
}

// latestCommitted returns the newest committed epoch, or nil.
func latestCommitted(tx *bolt.Tx) (*pb.Epoch, error) {
	c := tx.Bucket(epochs).Cursor()
	for k, v := c.Last(); k != nil; k, v = c.Prev() {
		e, err := decode(v)
		if err != nil {
			return nil, err
		}
		if e.State == pipeline.Committed {
			return e, nil
		}
	}
	return nil, nil
}

// add assigns the next ID and stores a new PENDING epoch.
func add(tx *bolt.Tx, kind pb.EpochKind, payload []byte, parent uint64) (*pb.Epoch, error) {
	id, err := tx.Bucket(epochs).NextSequence()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	e := &pb.Epoch{
		Id:            id,
		Kind:          kind,
		State:         pipeline.Pending,
		Payload:       payload,
		Sha256:        hex.EncodeToString(sum[:]),
		ParentLkgId:   parent,
		CreatedUnixMs: time.Now().UnixMilli(),
	}
	if err := put(tx, e); err != nil {
		return nil, err
	}
	return e, note(tx, "epoch %d created kind=%s", id, kind)
}

// Create records a submitted config. It fails with ErrBusy or ErrBlocked.
// Only one epoch is ever in flight, and it is always the newest one.
func (l *Log) Create(payload []byte) (*pb.Epoch, error) {
	var out *pb.Epoch
	err := l.db.Update(func(tx *bolt.Tx) error {
		cur, err := last(tx)
		if err != nil {
			return err
		}
		if cur != nil && !pipeline.Terminal(cur.State) {
			return fmt.Errorf("%w: epoch %d is %s", ErrBusy, cur.Id, cur.State)
		}
		sum := sha256.Sum256(payload)
		if by := tx.Bucket(blocked).Get([]byte(hex.EncodeToString(sum[:]))); by != nil {
			return fmt.Errorf("%w by epoch %d", ErrBlocked, binary.BigEndian.Uint64(by))
		}
		good, err := latestCommitted(tx)
		if err != nil {
			return err
		}
		out, err = add(tx, pb.EpochKind_EPOCH_KIND_CHANGE, payload, good.GetId())
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Apply moves an epoch by one event. When the move leaves a region on a failed
// candidate, the rollback epoch is created in the same transaction.
func (l *Log) Apply(id uint64, ev pipeline.Event, reason string) (e, rollback *pb.Epoch, err error) {
	err = l.db.Update(func(tx *bolt.Tx) error {
		data := tx.Bucket(epochs).Get(key(id))
		if data == nil {
			return fmt.Errorf("epoch %d: %w", id, ErrNotFound)
		}
		if e, err = decode(data); err != nil {
			return err
		}
		from := e.State
		to, err := pipeline.Next(e.Kind, from, ev)
		if err != nil {
			return fmt.Errorf("epoch %d: %w", id, err)
		}
		e.State, e.Reason = to, reason
		if err := put(tx, e); err != nil {
			return err
		}
		if err := note(tx, "epoch %d %s -> %s on %s: %s", id, from, to, ev, reason); err != nil {
			return err
		}
		if pipeline.Blocks(to) {
			if err := tx.Bucket(blocked).Put([]byte(e.Sha256), key(id)); err != nil {
				return err
			}
		}
		if !pipeline.NeedsRollback(from, to) {
			return nil
		}
		good, err := latestCommitted(tx)
		if err != nil || good == nil {
			return err // with nothing committed, agents keep their bootstrap LKG
		}
		rollback, err = add(tx, pb.EpochKind_EPOCH_KIND_ROLLBACK, good.Payload, good.Id)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return e, rollback, nil
}

// Get returns one epoch.
func (l *Log) Get(id uint64) (*pb.Epoch, error) {
	var out *pb.Epoch
	err := l.db.View(func(tx *bolt.Tx) (err error) {
		data := tx.Bucket(epochs).Get(key(id))
		if data == nil {
			return fmt.Errorf("epoch %d: %w", id, ErrNotFound)
		}
		out, err = decode(data)
		return err
	})
	return out, err
}

// List returns up to limit epochs, newest first.
func (l *Log) List(limit int) ([]*pb.Epoch, error) {
	var out []*pb.Epoch
	err := l.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(epochs).Cursor()
		for k, v := c.Last(); k != nil && len(out) < limit; k, v = c.Prev() {
			e, err := decode(v)
			if err != nil {
				return err
			}
			out = append(out, e)
		}
		return nil
	})
	return out, err
}

// InFlight returns the unfinished epoch, or nil.
func (l *Log) InFlight() (*pb.Epoch, error) {
	list, err := l.List(1)
	if err != nil || len(list) == 0 || pipeline.Terminal(list[0].State) {
		return nil, err
	}
	return list[0], nil
}

// Unblock allows a blocked hash again and records who did it and why.
func (l *Log) Unblock(sum, who, why string) (*pb.Epoch, error) {
	var out *pb.Epoch
	err := l.db.Update(func(tx *bolt.Tx) error {
		by := tx.Bucket(blocked).Get([]byte(sum))
		if by == nil {
			return fmt.Errorf("blocked hash: %w", ErrNotFound)
		}
		var err error
		if out, err = decode(tx.Bucket(epochs).Get(by)); err != nil {
			return err
		}
		if err := tx.Bucket(blocked).Delete([]byte(sum)); err != nil {
			return err
		}
		return note(tx, "override hash=%s who=%q why=%q", sum, who, why)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
