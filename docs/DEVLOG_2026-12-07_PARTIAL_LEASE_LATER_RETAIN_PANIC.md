# 2026-12-07 — Partial lease rollback when a later retain panics

## Scenario

Added `internal/runtime/object_reference_transaction_partial_lease_panic_test.go` with `TestCloneOwnedObjectReferencesRetainsPartialLeaseBeforeLaterRetainPanic`.

The UDT's deterministic ascending field acquisition order is Alpha, Beta, Gamma:

- Alpha returns a valid owned lease.
- Beta returns a non-nil lease together with an error. The lease is still an acquired resource and must enter the rollback transaction.
- Gamma panics from `RetainObjectReference`.
- Both Beta and Alpha inject a first-attempt Release error during rollback.

## Assertions

- The original Gamma panic remains discoverable through `errors.Is`.
- The propagated panic error exposes `PendingObjectReferenceCleanup` through `errors.As`.
- Initial rollback visits Beta then Alpha.
- Both failed obligations remain available for retry in acquisition order.
- Retry visits Beta then Alpha, succeeds, and a further retry performs no additional Release.

## Implementation assessment

The existing `cloneOwnedObjectReferences` path already tracks a non-nil lease returned with an error, and its deferred panic boundary already joins rollback failures with the original panic. This change adds a combined regression for the interaction of those two safeguards; it does not claim a production-code fix.

## Verification

Test commit: `94f04da0595b383e7203ff010c78c18b4a19b75a`.

No local Go toolchain execution is available in this session. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows Automation passed until a runner actually executes the relevant steps.
