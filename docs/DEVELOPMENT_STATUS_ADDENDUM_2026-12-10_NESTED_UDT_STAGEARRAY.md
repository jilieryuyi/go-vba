# Nested UDT and object-array StageArray coverage — 2026-12-10

- Extended `host_argument_stage_array_ownership_test.go` with a recursive object graph: Host array element -> OuterRecord UDT -> InnerRecord UDT -> native object field, plus a nested object array field.
- The metadata ElementDefault carries the same nested UDT/object-array graph independently.
- The regression asserts object identity at both the scalar object field and nested array element for both callback inputs.
- The fixture checks eight independent Retain calls across source array/default and callback snapshots, four callback-scoped releases on return, and all eight releases after caller-owned source values are closed.
- This remains a test-only change; no production code was altered.
- GitHub Actions Run 48461424655 failed before exposing job steps or logs for both Go 1.23 and Windows Automation. Failed jobs were re-run; the retry outcome must be checked separately. No local repository checkout was possible in this session, so compilation and tests are not claimed as passed.

## Partial nested clone failure regression

Added `TestCloneOwnedObjectReferencesPreservesPartialNestedRollbackCleanup`. It constructs a nested UDT with two object fields, injects failure on the second Retain, then injects failure on rollback Release of the first acquired lease. The test asserts the returned error exposes `PendingObjectReferenceCleanup`, the pending count remains one, Retry completes exactly once, and closing the non-owning source value does not release clone-owned leases.

This is test coverage of the existing atomic clone/rollback implementation; production code was not changed. GitHub Actions status is pending/unknown until the run for the latest test commit completes. No test pass is claimed.

## Owner-token shutdown regression

Added `TestOwnerTokenWaitsForPendingRecursiveCloneRollbackCleanup`. The test performs an owner-aware recursive clone, injects a later Retain failure and a rollback Release failure, closes owner admission, and asserts the owner token's Done channel remains open while the pending lease exists. After `PendingObjectReferenceCleanup.Retry` succeeds, Done closes and outstanding ownership reaches zero. This establishes the contract between retryable clone rollback and owner-token teardown; it does not yet prove every EvaluationContext path registers and retries pending cleanup automatically.
