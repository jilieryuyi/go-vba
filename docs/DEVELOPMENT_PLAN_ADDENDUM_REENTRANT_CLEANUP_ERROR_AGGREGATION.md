# Development plan addendum — reentrant cleanup error aggregation

## P10-RC-05: Preserve all reentrant cleanup failures

**Status:** regression committed; execution pending.

### Scope

Verify that one cleanup drain preserves every independent Release failure encountered while draining both its initial detached batch and work registered reentrantly by callbacks.

### Acceptance criteria

- [x] Inject an active-owner Release failure.
- [x] Register a second owner from the active Release callback.
- [x] Inject repeated Release failures in the reentrant owner.
- [x] Assert the first drain's returned error matches both failure sentinels through `errors.Is`.
- [x] Assert the subsequent retry exposes the reentrant failure.
- [x] Preserve exact LIFO callback order and per-owner attempt counts.
- [x] Assert cleanup is complete only after every retained owner succeeds.
- [ ] Focused Go 1.23 test passes.
- [ ] Full test suite, race detector, and vet pass.
- [ ] Windows/amd64 Automation matrix passes.

### Evidence

Test: `internal/runtime/automation_owned_reference_cell_reentrant_failure_retry_test.go`

Devlog: `docs/DEVLOG_2026-12-08_REENTRANT_CLEANUP_ERROR_AGGREGATION.md`

Commit: `9c9eaad5`.

This task verifies the native Automation ownership boundary. It does not change or claim completion of VBA language semantics.
