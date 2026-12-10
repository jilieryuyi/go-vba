# Nested UDT / object-array StageArray handoff — 2026-12-10

The StageArray test suite now includes a deep ownership graph:
`Array -> OuterRecord -> InnerRecord -> Reference` plus `InnerRecord.References[0]`, with the same graph independently present in HostArrayArgumentMetadata.ElementDefault.

The test asserts four native object edges in the source array/default pair and four corresponding edges in callback snapshots. It verifies all four callback leases are released at callback return and all source leases are released when the source values are closed.

No production change was made. Next, add partial-retain failure injection for recursive cloning: fail acquisition at a later nested object leaf, verify already acquired earlier leases are rolled back or retained as retry obligations, and ensure the Host transaction is not closed before cleanup completes. Then exercise the graph end-to-end through transactional ReadArray and interpreter staging.

Validation is still blocked by Actions jobs that report failure with `steps: null` and `logs_url: null`. Run 48461424655 was re-run; inspect its retry/attempt before treating CI as evidence. No local compilation or test pass is claimed.

## Latest addition: partial recursive clone rollback failure

A new test injects a second-leaf Retain failure in a nested UDT and a first-leaf rollback Release failure. The test verifies the clone error retains a `PendingObjectReferenceCleanup` handle and that Retry releases the pending lease exactly once. The source graph uses non-owning `ObjectValue` leaves; ownership is acquired by the clone, not by construction.

Latest test commit: `3dae5e2c93135558a1f1fad5f5da5dd69959ff78`.
The initial workflow for the preceding commit was queued; check the workflow associated with the latest commit before drawing CI conclusions. No local compile/test execution is claimed.

## Owner-token shutdown regression

Added `TestOwnerTokenWaitsForPendingRecursiveCloneRollbackCleanup`. The test performs an owner-aware recursive clone, injects a later Retain failure and a rollback Release failure, closes owner admission, and asserts the owner token's Done channel remains open while the pending lease exists. After `PendingObjectReferenceCleanup.Retry` succeeds, Done closes and outstanding ownership reaches zero. This establishes the contract between retryable clone rollback and owner-token teardown; it does not yet prove every EvaluationContext path registers and retries pending cleanup automatically.
