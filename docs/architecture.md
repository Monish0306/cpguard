# Architecture (draft, to be frozen in Phase 1)

cpguard stops one bad configuration from crashing every region and stops
restarted workers from replaying it.

## Design rules

1. Epoch numbers only increase. A rollback is a new, higher epoch with the old LKG content.
2. Every config is a full snapshot with a SHA-256 hash.
3. A candidate is never saved as restart state until it is committed.
4. An agent can recover to LKG on its own, even if the daemon is down.
5. No reply means failure.
6. A live process is not a healthy service. Only a correct response counts.
7. A poisoned hash is remembered and refused.
