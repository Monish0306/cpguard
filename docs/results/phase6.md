# Phase 6: probes and circuit breaker
- Good config: committed in 3 of 3 regions.
- Bug C: passed sandbox; breaker tripped (61 of 61 probes failed, old config 0%).
- Bug D: passed sandbox; canary crashed (slice bounds); rolled back.
- Bug E: passed sandbox; canary crashed (nil map); rolled back.
- Canary restarts: 4 (2 for D, 2 for E). Regions B and C: 0.
- Note: bugs D and E were planted to evade the fixed sandbox tests.
