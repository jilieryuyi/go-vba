# Development plan addendum — Host Commit failure outside VBA handler

## P10-HA-04: Keep invocation-finalization failures outside procedure-local On Error

**Status:** regression committed; execution pending.

### Acceptance criteria

- [x] Exercise public Host ByRef invocation with `On Error Resume Next`.
- [x] Confirm a locally handled VBA runtime error does not escape.
- [x] Inject a definite Host Commit rejection after the procedure returns.
- [x] Preserve the Host Commit failure as the invocation result.
- [x] Assert structured `commit-failed`, no automatic Rollback after dispatch, and one Close.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test: `internal/interpreter/host_procedure_transaction_error_handler_test.go`

Devlog: `docs/DEVLOG_2026-12-08_HOST_COMMIT_FAILURE_OUTSIDE_VBA_HANDLER.md`

Commit: `b80fcb1c`.

Checked items record committed regression coverage, not verified runtime execution.

- [x] Cover both procedure-local `On Error Resume Next` and `On Error GoTo Handler` + `Resume Next`.

Additional test commit: `5ce379f6`.
