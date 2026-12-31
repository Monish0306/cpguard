// Package pipeline holds the epoch state machine. It does no I/O, so every
// transition in docs/state-machine.md can be tested directly.
package pipeline

import (
	"fmt"

	pb "github.com/Monish0306/cpguard/proto"
)

// Event is something that happened to an epoch.
type Event string

// Events listed in docs/state-machine.md.
const (
	Start       Event = "START"
	ShadowPass  Event = "SHADOW_PASS"
	ShadowFail  Event = "SHADOW_FAIL"
	Ack         Event = "ACK"
	Nack        Event = "NACK"
	Crash       Event = "CRASH"
	AckTimeout  Event = "ACK_TIMEOUT"
	InfraError  Event = "INFRA_ERROR"
	SoakPass    Event = "SOAK_PASS"
	BreakerTrip Event = "BREAKER_TRIP"
	RegionPass  Event = "REGION_PASS"
	AllPass     Event = "ALL_PASS"
	Recover     Event = "RECOVER"
)

// Short names for the generated state constants.
const (
	Pending   = pb.EpochState_EPOCH_STATE_PENDING
	Shadow    = pb.EpochState_EPOCH_STATE_SHADOW
	Canary    = pb.EpochState_EPOCH_STATE_CANARY
	Soak      = pb.EpochState_EPOCH_STATE_SOAK
	Promoting = pb.EpochState_EPOCH_STATE_PROMOTING
	Committed = pb.EpochState_EPOCH_STATE_COMMITTED
	Rejected  = pb.EpochState_EPOCH_STATE_REJECTED
	Poisoned  = pb.EpochState_EPOCH_STATE_POISONED
	Failed    = pb.EpochState_EPOCH_STATE_FAILED
)

type table map[pb.EpochState]map[Event]pb.EpochState

var change = table{
	Pending: {Start: Shadow, Recover: Shadow},
	Shadow:  {ShadowPass: Canary, ShadowFail: Rejected, InfraError: Failed, Recover: Shadow},
	Canary: {
		Ack: Soak, Nack: Poisoned, Crash: Poisoned,
		AckTimeout: Failed, InfraError: Failed, Recover: Failed,
	},
	Soak: {
		SoakPass: Promoting, BreakerTrip: Poisoned, Nack: Poisoned, Crash: Poisoned,
		InfraError: Failed, Recover: Failed,
	},
	Promoting: {
		RegionPass: Promoting, AllPass: Committed,
		BreakerTrip: Poisoned, Nack: Poisoned, Crash: Poisoned,
		AckTimeout: Failed, InfraError: Failed, Recover: Failed,
	},
}

// A rollback carries content already proven good, so it never fails for good:
// it is retried until every connected region has it.
var rollback = table{
	Pending: {Start: Promoting, Recover: Pending},
	Promoting: {
		AllPass: Committed, Recover: Promoting,
		Nack: Promoting, Crash: Promoting, AckTimeout: Promoting,
	},
}

// Next returns the state that follows, or an error for an unlisted pair.
func Next(kind pb.EpochKind, state pb.EpochState, ev Event) (pb.EpochState, error) {
	t := change
	if kind == pb.EpochKind_EPOCH_KIND_ROLLBACK {
		t = rollback
	}
	if next, ok := t[state][ev]; ok {
		return next, nil
	}
	return state, fmt.Errorf("illegal event %s in state %s (%s)", ev, state, kind)
}

// Terminal reports whether an epoch can no longer change.
func Terminal(s pb.EpochState) bool {
	return s == Committed || s == Rejected || s == Poisoned || s == Failed
}

// Blocks reports whether reaching s proves the config bad.
func Blocks(s pb.EpochState) bool { return s == Rejected || s == Poisoned }

// NeedsRollback reports whether moving from -> to may have left a region
// running the failed candidate.
func NeedsRollback(from, to pb.EpochState) bool {
	reached := from == Canary || from == Soak || from == Promoting
	return reached && (to == Poisoned || to == Failed)
}
