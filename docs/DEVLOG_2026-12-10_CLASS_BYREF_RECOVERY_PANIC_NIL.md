# Development log — Class ByRef recovery panic(nil) safety

Date: 2026-12-10

## Change

Extended the panic(nil) audit from Host Argument Lease into the Class Instance ByRef recovery subsystem.

In `internal/interpreter/class_runtime.go`:

- `retryHostByRefCompensation` now detects callback panic through an independent completion flag. A Host `ArgumentReference.Write` panic(nil) is recorded as a failed compensation attempt, the current task remains retained, and unattempted tasks remain queued.
- `acquireHostByRefRecoveryLease` and `releaseHostByRefRecoveryLease` now convert panic(nil) into typed callback errors, preserving the recovery lease state for retry.
- `safeLifecyclePanicMessage` now actually recovers formatter panics before returning its fallback diagnostic.

## Regression coverage

- Extended `class_byref_recovery_lease_panic_cause_test.go` with nil-panic acquisition and release tests.
- Extended `class_byref_recovery_panic_queue_test.go` with `TestHostByRefRecoveryPanicNilPreservesRetryableTask`, proving a panicking task remains failed/retained and can be retried without replaying completed work.

## Commits

- `aa86e493` — nil-panic-safe Class recovery lease callbacks.
- `5e418bcb` — nil-panic recovery lease tests.
- `c4132933` — preserve ByRef compensation tasks after panic(nil).

## Validation

No local Go test, race, vet, or gofmt run is claimed. The changes await a successful CI execution.

## Next

Continue the Class Instance teardown audit: check Class_Terminate and field/environment cleanup panic boundaries, explicit Dispose re-entry, and whether class reference lease state is preserved across partial teardown errors.
