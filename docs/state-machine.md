# Epoch state machine

Terminal states: COMMITTED, REJECTED, POISONED, FAILED.
Any (state, event) pair not listed here is an error and changes nothing.

## Change epochs

| From | Event | To | Side effect |
|---|---|---|---|
| (none) | SUBMIT | PENDING | Refuse if busy, learning, or hash is blocked |
| PENDING | START | SHADOW | Start sandbox |
| SHADOW | SHADOW_PASS | CANARY | Prepare canary |
| SHADOW | SHADOW_FAIL | REJECTED | Remember hash; record the failing test or antibody |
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
| PENDING | RECOVER | PENDING | epochd restarted before starting it |

## Crash learning job

A job, not an epoch state. It starts when an epoch becomes POISONED by a crash.
The poisoned epoch stays POISONED.

| From | Event | To | Side effect |
|---|---|---|---|
| (none) | CRASH_REPORTED | REPRODUCING | Replay captured requests |
| REPRODUCING | NOT_REPRODUCED | GAVE_UP | Block hash only, report |
| REPRODUCING | REPRODUCED | ISOLATING | Delta debugging |
| ISOLATING | ISOLATED | CHECKING | Replay on LKG |
| CHECKING | LKG_PASSES | LEARNED | Store antibody |
| CHECKING | LKG_CRASHES | GAVE_UP | Alert: code bug |
| any non-final | TIMEOUT or INFRA_ERROR | GAVE_UP | Report |

LEARNED and GAVE_UP are final.
