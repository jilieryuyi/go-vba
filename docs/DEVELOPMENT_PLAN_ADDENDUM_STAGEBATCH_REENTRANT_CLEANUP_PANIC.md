# Development plan addendum — StageBatch cleanup panic/re-entry

## P10-RC-05: Panic recovery with reentrant StageBatch cleanup

**Status:** regression committed; execution pending.

### Acceptance criteria

- [x] A rejected candidate invokes a Release callback while the transaction cleanup lock is active.
- [x] The callback re-enters StageBatch and displaces a previously staged owner.
- [x] The displaced owner is queued rather than released recursively.
- [x] The callback panics after re-entry; the panic cause and cleanup classification remain discoverable.
- [x] RetryCleanup releases the failed candidate and displaced owner in reverse acquisition order.
- [x] Rollback releases the replacement installed by the reentrant StageBatch.
- [ ] Focused test passes on Go 1.23.
- [ ] Full test suite, race detector, and vet pass.
- [ ] Windows/amd64 Automation matrix passes.

Test: `internal/runtime/automation_owned_reference_transaction_cleanup_test.go`

Devlog: `docs/DEVLOG_2026-12-08_STAGEBATCH_REENTRANT_CLEANUP_PANIC.md`

Commit: `94d7f6c4`.

The checked items describe regression coverage, not verified runtime behavior.
