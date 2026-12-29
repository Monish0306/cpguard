# cpguard architecture (v0.1, review before freezing)

cpguard stops one bad configuration from crashing every region and stops
restarted workers from replaying it.

## System diagram

```mermaid
flowchart TD
    CLI["epochctl / SDK"] -->|Submit| P
    subgraph D["epochd"]
        P["Pipeline and breaker"] --> LOG["Epoch log"]
        P --> SB["Sandbox runner"]
        P --> PR["Prober"]
    end
    SB --> BOX["Docker sandbox with the same worker"]
    P <-->|gRPC stream| C["Canary: agent, worker, LKG"]
    P <-->|gRPC stream| B["Region B: agent, worker, LKG"]
    P <-->|gRPC stream| E["Region C: agent, worker, LKG"]
    PR -.->|real requests| C
    PR -.-> B
    PR -.-> E
```

## Rollout flow

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> SHADOW
    SHADOW --> REJECTED: test fails
    SHADOW --> CANARY: test passes
    CANARY --> SOAK: ACK
    SOAK --> PROMOTING: healthy
    PROMOTING --> COMMITTED: all regions pass
    CANARY --> POISONED: crash or NACK
    SOAK --> POISONED: breaker trips
    PROMOTING --> POISONED: breaker trips
    SHADOW --> FAILED: cannot decide
    CANARY --> FAILED: cannot decide
    SOAK --> FAILED: cannot decide
    PROMOTING --> FAILED: cannot decide
```

A POISONED or FAILED rollout that reached a region is followed by a new rollback epoch.

## Components

| Component | Responsibility |
|---|---|
| epochd | Accepts configs, keeps the epoch log, runs the pipeline and circuit breaker |
| sandbox | Runs the candidate in a disposable copy of the worker (part of epochd) |
| prober | Sends real requests to each region (part of epochd) |
| agent | One per region. Supervises the worker and holds the local LKG |
| worker | Reverse proxy, the data plane |
| epochctl / SDK | Submit and inspect epochs |

Agents dial epochd and keep one bidirectional gRPC stream open.

## Design rules

1. Epoch numbers only increase. A rollback is a new, higher epoch with the LKG content.
2. Every config is a full snapshot. Its hash is SHA-256 of the exact payload bytes.
3. A candidate is never saved as restart state until it is committed.
4. An agent can return to LKG on its own, without epochd.
5. No reply means failure.
6. A live process is not a healthy service. Only a correct response counts.
7. A hash proven bad is remembered and refused.
8. Only one rollout runs at a time. Submit is refused while one is in flight.

## Bad config vs bad luck

- REJECTED or POISONED: the config caused the fault. Remember its hash.
- FAILED: we could not decide (Docker down, agent lost, epochd restarted).
  Do not remember the hash, so it can be submitted again.

## Agent rules

- Boot from LKG only. A new agent ships with a bootstrap config as its first LKG.
- Persist highest_epoch_seen. Ignore older epochs. The same epoch with the same hash is safe to receive again.
- Write LKG atomically: temporary file, fsync, rename, fsync directory. Keep the previous LKG as backup.
- Verify the hash before loading any file.
- Candidate crashes 2 times in 30 s: revert to LKG and send CrashReport.
- Uncommitted candidate and epochd unreachable for 30 s: revert to LKG.
- Uncommitted candidate for 5 minutes, even while connected: revert to LKG.

## Commit point

epochd writes COMMITTED to its log first, then sends Commit. On Register, epochd
compares the agent LKG with the latest committed epoch and resends it if behind.

## Out of scope for now

Replicated epochd, authentication (mTLS is a later hardening step), multiple concurrent rollouts.
