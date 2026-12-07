# Development plan addendum — Host Rollback / Close panic aggregation

## P10-HA-03: Preserve execution and cleanup failures at the public boundary

**Status:** regression committed; execution pending.

### Acceptance criteria

- [x] Invoke public VBA procedure with transactional Host ByRef.
- [x] Cause an unhandled VBA error after local ByRef mutation.
- [x] Inject Rollback panic and Close panic.
- [x] Preserve all three causes through `errors.Is`.
- [x] Expose structured `rollback-failed` outcome.
- [x] Do not Commit; attempt Rollback and Close exactly once.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test: `internal/interpreter/host_procedure_transaction_outcome_test.go`

Devlog: `docs/DEVLOG_2026-12-08_HOST_ROLLBACK_CLOSE_PANIC_AGGREGATION_E2E.md`

Commit: `a0dbf31f`.

Checked items describe committed test coverage, not a verified runtime pass.
