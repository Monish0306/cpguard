# Reading notes

Draft. "Limitation" and "What we borrow" are our assessment in relation to
cpguard. Verify each row against the paper before citing it.

## Papers

| Paper | Problem | Method | Result | Limitation (for our goal) | What we borrow |
|---|---|---|---|---|---|
| [Sun et al., OSDI 2020](https://www.usenix.org/conference/osdi20/presentation/sun) (base) | Valid-looking config changes still cause failures | Test the changed values together with the code that uses them (ctests) | Detected 96.9% of the real-world failures evaluated | Depends on what existing tests exercise; no staged rollout or runtime recovery | Run the real worker on the candidate before rollout |
| [Tang et al., SOSP 2015](https://web.eecs.utk.edu/~qcao1/cs560/papers/holistic.pdf) | Managing frequent config changes at very large scale | Config as code, review, validators, automated canary, distribution | Describes the system used in production at Facebook | Large in-house platform; replay by crashing workers is not its focus | Versioned changes and canary before wide rollout |
| [Li et al. (Gandalf), NSDI 2020](https://www.usenix.org/conference/nsdi20/presentation/li) | Deciding whether a rollout is safe to continue | Correlates fault signals with rollouts, then decides go or stop | Data plane: 92.4% precision, 100% recall; control plane: 94.9%, 99.8% | Needs signals from a large fleet; acts after deployment has begun | Health signals drive a circuit breaker |
| [Xu et al., OSDI 2016](https://www.usenix.org/conference/osdi16/technical-sessions/presentation/xu) | Config errors stay hidden until the value is used | PCheck analyses code and generates early checks | Detected over 75% of the real-world latent errors studied | Needs source code analysis | Send test requests, do not only load the file |
| [Huang et al., HotOS 2017](https://www.microsoft.com/en-us/research/publication/gray-failure-achilles-heel-cloud-scale-systems/) | Systems look healthy while users see failures | Analysis of production cloud incidents | Identifies differential observability as a key trait | Analyses the problem; it is not a rollout mechanism | Judge health by real requests, not process checks |

## Existing tools

| Tool | What it already does | What cpguard aims to do differently |
|---|---|---|
| [Argo Rollouts](https://github.com/argoproj/argo-rollouts) | Kubernetes canary and blue-green, metric analysis, automated promotion and rollback | Works on config epochs outside Kubernetes; sandbox test and worker-level replay guard built in |
| [Flagger](https://docs.flagger.app) | Progressive delivery on Kubernetes, metric checks, webhooks including pre-rollout tests, rollback; also reacts to ConfigMap and Secret changes | Runs the real parser on each candidate by default and remembers bad hashes |
| [Envoy](https://www.envoyproxy.io/docs/envoy/v1.40.2/configuration/operations/config_validation/config_validation.html) | Validates dynamic config, rejects bad updates (NACK) and keeps the last valid one; supports custom validators | Covers crashes that validation misses, plus staged regional rollout with live probes; specific to no single proxy |

## Post-mortems

- [Clever Cloud, 27 August 2026](https://www.clever.cloud/developers/postmortem/2026-08-27/): a hostname with a trailing slash crashed workers; the same state was replayed. Lesson: never restart from the state that caused the crash.
- [Google Cloud, June 2025](https://status.cloud.google.com/incidents/ow5i3PPK96RduMcb1SsW): a policy with blank fields spread globally and hit an unexercised code path. Lesson: stage data changes as carefully as code.

## Method behind the contribution

| Paper | Idea | What we borrow | What differs |
|---|---|---|---|
| [Zeller, FSE 2002](https://dl.acm.org/doi/pdf/10.1145/587051.587053) | Narrow down the cause of a failure by repeated automated testing | Delta debugging | We apply it to config entries and requests during a rollout |

## Prior work search (fill in before claiming novelty)

| Date | Where | Search words | Closest result | How ours differs |
|---|---|---|---|---|
| | Google Scholar | configuration rollout crash reproduction | | |
| | Google Scholar | regression tests from production failures configuration | | |
| | Google Patents | canary crash test configuration deployment | | |
