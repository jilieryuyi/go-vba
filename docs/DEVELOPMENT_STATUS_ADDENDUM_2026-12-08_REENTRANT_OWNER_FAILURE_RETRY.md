# 2026-12-08 — Reentrant owner Release failure retry

- [x] Add source-level regression for an owner registered from a Release callback after the cell has closed.
- [x] Inject failure in the active owner's Release and repeated failures in the reentrant owner's Release.
- [x] Assert the active drain continues to the source owner despite independent cleanup failures.
- [x] Assert deterministic LIFO retry ordering and exact Release attempt counts.
- [x] Assert cleanup status remains incomplete until every retained owner is released.
- [ ] Run gofmt and the focused regression on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 Automation tests on a runner that exposes job steps and logs.

Commits: `ddc44d71`, `9c9ef1ab`, `da06797f`.

Verification is pending. The new test is regression intent, not a verified pass.
