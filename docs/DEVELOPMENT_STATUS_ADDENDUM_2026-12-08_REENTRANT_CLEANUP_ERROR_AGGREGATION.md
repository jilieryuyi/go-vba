# 2026-12-08 — Reentrant cleanup error aggregation

- [x] Extend the reentrant owner failure regression with a stable error sentinel.
- [x] Assert the first drain preserves both the active owner's and reentrant owner's failures through `errors.Is`.
- [x] Assert the next retry identifies the reentrant owner's failure.
- [x] Preserve exact callback order, attempt counts, and final cleanup completion assertions.
- [ ] Run gofmt and the focused regression on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 Automation tests on a runner with usable job logs.

Implementation/test commit: `9c9eaad5`.
Devlog: [DEVLOG_2026-12-08_REENTRANT_CLEANUP_ERROR_AGGREGATION.md](DEVLOG_2026-12-08_REENTRANT_CLEANUP_ERROR_AGGREGATION.md).

Verification remains pending. The test strengthens the error-aggregation contract but is not evidence of a passing execution.
