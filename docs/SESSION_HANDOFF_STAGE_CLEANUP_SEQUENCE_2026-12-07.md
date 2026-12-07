# GoVBA session handoff — 2026-12-07 Stage cleanup sequence

## Project constraints

- Repository: `jilieryuyi/go-vba`.
- Implement the VBA language runtime and interpreter in Go, targeting deep Microsoft Office VBA compatibility.
- Do not rebuild the user's existing Go Office kernel. Office integration belongs in a later adapter layer.
- Continue making substantial code changes with regression tests and repository handoff notes.

## Current cleanup-order implementation

File: `internal/runtime/automation_owned_reference.go`.

Transaction pending obligations now have stable per-owner sequence numbers:
- `pendingOrder map[*AutomationOwnedValue]uint64`
- `nextPendingOrder uint64`
- `assignPendingOrderLocked`
- `mergePendingLocked`
- `closeOwners` reserves sequence numbers before callbacks and merges failures in acquisition order.
- `closeOneOwned` now does the same for direct single-owner cleanup paths.

The direct Stage audit found and fixed a gap: Stage replacement and rejected Stage previously invoked Close before reserving a sequence. Their Release callbacks could enqueue newer obligations first. Both now use `closeOneOwned`, which reserves order, calls Close outside locks, then queues failure or removes successful metadata.

Regression test:
- `internal/runtime/automation_owned_reference_stage_cleanup_order_test.go`
- `TestAutomationOwnedReferenceRejectedStageReservesOrderBeforeRelease`
- Forces A's older callback to block while newer B fails and queues. Final retry must release B then A.
- Expected events: `A, B, B, A`.

Commits:
- `14d2ceb9ac8cf0d4f2f30b1040468b28f8da7248` production helper and Stage integration.
- `92554a829f94f5d2df119321748e9da46e7e0f83` regression test.
- `e3ec2e8087115d89aa19763663abdaa12368fc88` import ordering.
- Devlog: `docs/DEVLOG_2026-12-07_STAGE_CLEANUP_SEQUENCE.md`.

Previous related change:
- `896287dc05a5918da27d7d37de6af7752ef5bef0` reserves batch cleanup order before Release callbacks.
- `4d57b2f6899203812aa266e3c1b0b8798d7873cf` concurrent RetryCleanup order regression.

## Verification

No local Go compiler/test/race/vet execution has been performed. Check GitHub Actions job runner IDs and steps; a failure before runner allocation is infrastructure failure, not a code test result.

## Next

Audit `StageBatch`:
- Old staged owners are detached as a batch and passed to `closeOwners`; sequence reservation currently happens immediately before the first Release callback.
- Confirm callback-created pending owners cannot receive an earlier sequence.
- Check all error cleanup branches for cloned-but-uncommitted owners.
- Add a deterministic test where a batch contains multiple owners and one callback enqueues a newer pending owner while remaining batch callbacks are still outstanding.
- Inspect Commit/Rollback paths for any direct Close calls bypassing the sequence helpers.

Keep COM callbacks outside `tx.mu`.
