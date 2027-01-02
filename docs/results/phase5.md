# Phase 5: shadow sandbox
- Good config: passed the sandbox, committed in 3 of 3 regions.
- Bug A: rejected in the sandbox (crash while loading).
- Bug B: rejected in the sandbox (crash on first test request).
- Region restarts for A and B: 0 (Phase 4, without sandbox: 2 each on the canary).
