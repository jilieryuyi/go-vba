# 2026-12-08 — Err.Source project identity fallback

- [x] Verify omitted `Err.Raise` Source uses project identity.
- [x] Verify explicit empty Source does not fall back.
- [x] Verify explicit non-empty Source is retained.
- [x] Verify Host errors lacking Source use project identity.
- [ ] Run gofmt and focused Go 1.23 tests.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Tests are committed in `internal/interpreter/err_object_test.go`. Commits: `b7019384`, `2f27e977`. Execution pending.
