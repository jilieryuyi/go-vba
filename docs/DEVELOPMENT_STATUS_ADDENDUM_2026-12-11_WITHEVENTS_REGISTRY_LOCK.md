# Synchronize WithEvents pending-cleanup registry reads — 2026-12-11

## Production fix

In `internal/interpreter/class_runtime.go`, `finishDisposeUnderGuard` previously read `len(o.withEventsUnsubs)` while holding `eventMu`. The registry is transferred and updated under `withEventsMu` (with a consistent `withEventsMu` then `eventMu` lock order in `detachWithEvents`).

Changed disposal to snapshot the pending-unsubscriber state under `withEventsMu`, then separately acquire `eventMu` for active callback count and listener teardown. This aligns the read with the registry's ownership lock and avoids introducing an inverse lock order.

## Regression coverage

Added `TestClassInstanceDisposeSynchronizesPendingWithEventsRegistryRead` in `internal/interpreter/class_instance_with_events_cleanup_retry_test.go`. It races concurrent detach requests against disposal's final cleanup snapshot over repeated instances; run under `go test -race` to validate the lock discipline.

## Commits

- `01a974055d85c6ef1d93b010543ab56538543a48`: production synchronization fix.
- `8bb0cdfcccd040c568dfae3486a255a45356de05`: concurrent regression test.

## Validation

Not yet executed on a runner. Prior Actions runs completed without job step records, so this change is not claimed as compiled or race-clean.

## Follow-up

- Verify the new workflow run obtains a runner and emits steps/logs.
- Run focused class WithEvents cleanup tests with `-race`.
- If race-clean, continue auditing all WithEvents registry access and lock-order invariants.
