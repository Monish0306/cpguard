# cpguard

Blast-radius-bounded control-plane propagation and worker replay guard.

Status: Phase 2 complete (failing baseline).

## Run

    make test
    make run      # then: curl localhost:8080/healthz
    make docker

## Failure demo

The demo targets the compose stack in `deploy/compose.yaml`. Start it with
`make demo-up`; this broadcasts the good config and builds and starts the
services. Run `make status` to check the service health and restart counters.

Use the push targets to broadcast a config to the running workers:

- `make push-a` sends bug A, which puts `/` in the hostname. The worker
  panics while building its routing table and exits during startup.
- `make push-b` sends bug B, which omits `quota_per_min`. The worker starts,
  then panics on a matching request when it dereferences the missing quota.
- `make push-c` points the route at the nonexistent `missing:9000` backend,
  so requests to that route fail when the worker cannot reach the backend.
- `make push-good` restores the known good config.

When the demo is finished, run `make demo-down` to stop and remove its
services.
