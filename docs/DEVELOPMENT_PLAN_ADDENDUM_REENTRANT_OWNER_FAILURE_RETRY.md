# Development plan addendum — reentrant cleanup retry

## P10-RC-04: Reentrant owner cleanup failure retention

**Status:** implementation contract under regression verification; test committed, execution pending.

### Scope

Close the lifecycle gap where an Automation Release callback registers a new owned reference after its cell has entered the closed state, and that new reference's own Release fails. The cleanup queue must retain both the currently failing owner and the reentrantly registered owner without losing either obligation or releasing one owner concurrently.

### Acceptance criteria

- [x] Reentrant registration after Close is exercised while another cleanup pass owns the drain.
- [x] Active-owner Release failure is injected after reentrant registration.
- [x] Reentrant-owner Release failure is injected repeatedly to prove retry retention.
- [x] Independent source-owner cleanup still runs.
- [x] Exact callback order and attempt counts are asserted.
- [x] Final cleanup status is asserted only after all owners have been released.
- [ ] Focused test passes on Go 1.23.
- [ ] Full test suite, race detector, and vet pass.
- [ ] Windows/amd64 Automation test matrix passes.

### Evidence

Test: `internal/runtime/automation_owned_reference_cell_reentrant_failure_retry_test.go`

Devlog: `docs/DEVLOG_2026-12-08_REENTRANT_OWNER_FAILURE_RETRY.md`

Commits: `ddc44d71`, `9c9ef1ab`, `da06797f`.

This task does not claim VBA language compatibility completion; it hardens the native Host Adapter ownership boundary.
