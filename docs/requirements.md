# Requirements

## Functional
- F1 Submit a full config and get an epoch ID.
- F2 Validate it in a sandbox with test requests.
- F3 Roll out to the canary first, then one region at a time.
- F4 Probe each region with real requests.
- F5 Roll back automatically and remember bad hashes.
- F6 Restart workers only from LKG or the candidate under test, never a bad one.
- F7 Keep an audit log of every state change with its reason.

- F8 Capture recent requests, redacted, and attach them to crash reports.
- F9 Reproduce a canary crash and isolate the config entry and request.
- F10 Store antibodies and run them on every later candidate.
- F11 Turn learning on or off, for the comparison experiments.
- F12 Let a person override a blocked hash or disable an antibody, with a log entry.

## Non-functional (targets, to be measured)
- N1 Detect a canary fault in under 10 s.
- N2 Recover in under 15 s after the breaker trips.
- N3 No accepted epoch is lost if epochd restarts.
- N4 No good config rejected in 50 trials.

- N5 Finish learning within 60 s, or give up and report.
- N6 No query values, header values or bodies are stored.

## Breaker starting values
20 probes per second, 30 s soak, 3 s windows. Trip on over 5% errors in two
windows in a row, at least 50 samples each.

## Fault list
Hostname containing '/', empty quota field, unreachable backend, parser hang,
epochd killed mid-rollout, agent disconnected, dead worker with open port,
corrupt LKG file, old epoch delivered again, bad hash resubmitted.
Also: path trigger (bug D), header trigger (bug E), same weakness in a new
config, crash that cannot be reproduced, LKG also crashes, committed config
starts crashing, secrets in a captured request.
