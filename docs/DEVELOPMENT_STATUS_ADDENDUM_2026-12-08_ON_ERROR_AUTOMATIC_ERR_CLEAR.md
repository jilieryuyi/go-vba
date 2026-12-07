# 2026-12-08 — On Error automatic Err.Clear behavior

- [x] Cover `On Error GoTo Handler`.
- [x] Cover `On Error Resume Next`.
- [x] Cover `On Error GoTo 0`.
- [x] Assert Number, Description, Source, and Erl are reset.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Test: `internal/interpreter/err_object_test.go`. Code commit: `fd97988f`. Execution pending.

Specification: Microsoft VBA Clear method documentation says any On Error statement automatically clears Err properties.
