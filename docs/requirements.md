# Requirements

## Functional
- F1 Submit a full config and get an epoch ID.
- F2 Validate it in a sandbox with test requests.
- F3 Roll out to the canary first, then one region at a time.
- F4 Probe each region with real requests.
- F5 Roll back automatically and remember bad hashes.
- F6 Restart workers only from LKG or the candidate under test, never a bad one.
- F7 Keep an audit log of every state change with its reason.

## Non-functional (targets, to be measured)
- N1 Detect a canary fault in under 10 s.
- N2 Recover in under 15 s after the breaker trips.
- N3 No accepted epoch is lost if epochd restarts.
- N4 No good config rejected in 50 trials.

## Fault list
Hostname containing '/', empty quota field, unreachable backend, parser hang,
epochd killed mid-rollout, agent disconnected, dead worker with open port,
corrupt LKG file, old epoch delivered again, bad hash resubmitted.
