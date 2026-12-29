# Epoch state machine

Terminal states: COMMITTED, REJECTED, POISONED, FAILED.
Any (state, event) pair not listed here is an error and changes nothing.

## Change epochs

| From | Event | To | Side effect |
|---|---|---|---|
| (none) | SUBMIT | PENDING | Refuse if busy or hash is bad |
| PENDING | START | SHADOW | Start sandbox |
| SHADOW | SHADOW_PASS | CANARY | Prepare canary |
| SHADOW | SHADOW_FAIL | REJECTED | Remember hash |
| SHADOW | INFRA_ERROR | FAILED | After retries |
| CANARY | ACK | SOAK | Start probes |
| CANARY | NACK or CRASH | POISONED | Remember hash, roll back |
| CANARY | ACK_TIMEOUT or INFRA_ERROR | FAILED | Roll back |
| SOAK | SOAK_PASS | PROMOTING | Prepare next region |
| SOAK | BREAKER_TRIP, NACK or CRASH | POISONED | Remember hash, roll back |
| SOAK | INFRA_ERROR | FAILED | Roll back |
| PROMOTING | REGION_PASS | PROMOTING | Prepare next region |
| PROMOTING | ALL_PASS | COMMITTED | Send Commit |
| PROMOTING | BREAKER_TRIP, NACK or CRASH | POISONED | Remember hash, roll back |
| PROMOTING | ACK_TIMEOUT or INFRA_ERROR | FAILED | Roll back |
| PENDING or SHADOW | RECOVER | SHADOW | epochd restarted, validate again |
| CANARY, SOAK or PROMOTING | RECOVER | FAILED | Roll back |

## Rollback epochs

A rollback carries content already proven good, so it skips SHADOW and CANARY.

| From | Event | To | Side effect |
|---|---|---|---|
| (none) | CREATE_ROLLBACK | PENDING | New higher ID, LKG content |
| PENDING | START | PROMOTING | Prepare all regions |
| PROMOTING | ALL_PASS | COMMITTED | All connected regions ACKed; others catch up on Register |
| PROMOTING | RECOVER | PROMOTING | Send Prepare again |
| PROMOTING | NACK, CRASH or ACK_TIMEOUT | PROMOTING | Raise an alert and retry |
