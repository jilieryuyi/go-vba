# 2026-12-08 — Err.Erl nested procedure propagation

- [x] Raise an error on a numbered line inside a callee.
- [x] Catch the unhandled error in the caller's GoTo handler.
- [x] Assert Err.Erl reports the callee's failing line rather than the caller's call-site line.
- [x] Assert Err.Number survives propagation.
- [x] Assert procedure activation state is restored.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Test: `internal/interpreter/err_object_test.go`. Commit: `74d71ddc`. Execution pending.
