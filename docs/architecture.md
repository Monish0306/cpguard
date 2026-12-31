# cpguard architecture (v0.2: crash-learned immunity)

cpguard stops a bad configuration from spreading, and learns what triggered a
canary crash so later configurations can be tested for it.

## System diagram

```mermaid
flowchart TD
    CLI["epochctl / SDK"] -->|Submit| P
    subgraph D["epochd"]
        P["Pipeline and breaker"] --> LOG["Epoch log"]
        P --> SB["Sandbox runner"]
        P --> PR["Prober"]
        P --> CL["Crash learner"]
        CL --> AB["Antibody store"]
        AB --> SB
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
    SHADOW --> REJECTED: fixed test or antibody fails
    SHADOW --> CANARY: tests pass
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

A POISONED or FAILED rollout that reached a region is followed by a new rollback
epoch. A POISONED crash then starts the crash learning job.

## Components

| Component | Responsibility |
|---|---|
| epochd | Keeps the epoch log, runs the pipeline and circuit breaker |
| sandbox | Runs a candidate with fixed tests and antibodies |
| prober | Sends real requests to each region |
| crash learner | Reproduces a canary crash and isolates its trigger |
| antibody store | Saved triggers, in bbolt |
| agent | Supervises the worker, holds current and previous LKG and recent requests |
| worker | Reverse proxy, the data plane |
| epochctl / SDK | Submit, inspect, override |

Agents dial epochd and keep one bidirectional gRPC stream open.

## Design rules

1. Epoch numbers only increase. A rollback is a new, higher epoch with LKG content.
2. Every config is a full snapshot. Its hash is SHA-256 of the exact payload bytes.
3. A candidate is never saved as restart state until it is committed.
4. An agent can return to LKG on its own, without epochd.
5. If a committed config starts a crash loop, fall back to the previous LKG.
6. No reply means failure. A live process is not a healthy service.
7. REJECTED and POISONED block the hash. FAILED does not. An override is logged.
8. Only one rollout runs at a time, including its learning job.
9. Captured requests are redacted inside the worker.

## Crash learning

1. Capture: the worker logs method, path and allowed header names before
   handling a request. No query values, header values or bodies. The agent keeps 100.
2. Report: the agent reverts to LKG and sends the crash signature and requests.
3. Reproduce: replay them in the sandbox. If nothing crashes, block the hash only.
4. Isolate: delta debugging over changed entries, then over requests.
5. Check: replay on LKG. If LKG also crashes, it is a code bug. Alert, store nothing.
6. Learn: store the request as a template with its signature and source epoch.
7. Protect: send every template to every route of each later candidate.

Budget: 60 s. Re-verify antibodies when the worker image changes.

## Agent rules

- Boot from LKG only. A new agent ships with a bootstrap config as its first LKG.
- Persist highest_epoch_seen. Ignore older epochs; the same epoch and hash is safe to receive again.
- Write LKG atomically: temporary file, fsync, rename, fsync directory.
- Verify the hash before loading any file.
- Candidate crashes 2 times in 30 s: revert to LKG and send CrashReport.
- Uncommitted candidate not renewed by epochd for 30 s: revert to LKG.

## Commit point

epochd writes COMMITTED to its log first, then sends Commit. On Register, epochd
compares the agent LKG with the latest committed epoch and resends it if behind.

## Out of scope

Replicated epochd, concurrent rollouts, request-body triggers, crashes that
cannot be reproduced. Authentication is a later hardening step.
