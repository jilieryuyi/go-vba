# 2026-12-08 — Dispatch ByRef borrowed-object cleanup

- [x] Reproduce borrowed object being closed by a later preparation failure.
- [x] Assert no caller writes occur before preparation completes.
- [x] Stop closing borrowed Variant views on preparation failure.
- [x] Preserve open/bound state so the caller may repair the staged value and retry.
- [ ] Run focused regression on Go 1.23.
- [ ] Run `gofmt -l .`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 native Automation tests.

Test commit: `7279442e`.
Fix commit: `35547469`.
Devlog: [DEVLOG_2026-12-08_DISPATCH_BYREF_BORROWED_OBJECT_CLEANUP.md](DEVLOG_2026-12-08_DISPATCH_BYREF_BORROWED_OBJECT_CLEANUP.md).

Execution remains unverified.
