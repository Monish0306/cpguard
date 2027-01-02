package epochlog

import (
	pb "github.com/Monish0306/cpguard/proto"
	bolt "go.etcd.io/bbolt"
)

// LatestCommitted returns the newest committed epoch, or nil.
func (l *Log) LatestCommitted() (*pb.Epoch, error) {
	var out *pb.Epoch
	err := l.db.View(func(tx *bolt.Tx) (err error) {
		out, err = latestCommitted(tx)
		return err
	})
	return out, err
}
