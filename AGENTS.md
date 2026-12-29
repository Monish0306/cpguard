# cpguard rules for coding agents

- Language: Go. Read docs/architecture.md before changing code.
- Never break the design rules listed there.
- Use the standard library unless a dependency is approved.
- Every package has table-driven tests. Pass context.Context to I/O.
- No panics except the planted bugs in cmd/worker.
- Make small changes and list the files you touched.
- Run `make test` before saying a task is done.
