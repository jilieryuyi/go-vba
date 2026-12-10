# Nested UDT StageArray validation plan — 2026-12-10

- [x] Cover direct native object in an array element and metadata default.
- [x] Cover nested UDT object field ownership through StageArray.
- [x] Cover object-array nested inside a UDT nested inside the outer array.
- [x] Assert object identity is preserved at every graph depth.
- [x] Assert source and callback leases are independent and released exactly once.
- [ ] Run focused host adapter tests on an assigned Go 1.23 runner.
- [ ] Run full Go tests, race detector, vet, gofmt verification, and Windows Automation with actual step logs.
- [ ] Add failure injection for partial recursive retain (a later nested leaf fails to retain) and verify all earlier leaves are rolled back without losing retry obligations.
- [ ] Exercise the same nested graph through transactional ReadArray -> interpreter stage -> StageArray -> Commit/Rollback teardown.

## Additional failure-injection work

- [x] Inject failure on the second nested object Retain during recursive UDT cloning.
- [x] Inject failure when rollback releases the first acquired lease.
- [x] Assert the joined clone error exposes `PendingObjectReferenceCleanup`.
- [x] Assert pending cleanup remains visible and can be retried successfully.
- [x] Assert source values created with `ObjectValue` remain non-owning and do not release clone leases.
- [ ] Run focused and full tests on a functioning runner.
- [ ] Extend the same failure path to nested arrays and adapter StageArray cleanup.
- [ ] Verify teardown integrates pending cleanup with EvaluationContext lifecycle.

## Owner-token shutdown regression

Added `TestOwnerTokenWaitsForPendingRecursiveCloneRollbackCleanup`. The test performs an owner-aware recursive clone, injects a later Retain failure and a rollback Release failure, closes owner admission, and asserts the owner token's Done channel remains open while the pending lease exists. After `PendingObjectReferenceCleanup.Retry` succeeds, Done closes and outstanding ownership reaches zero. This establishes the contract between retryable clone rollback and owner-token teardown; it does not yet prove every EvaluationContext path registers and retries pending cleanup automatically.
