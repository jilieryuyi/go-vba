# Development log — Host Argument Lease panic(nil) recovery

Date: 2026-12-10

## Change

Audited the Host ByRef argument lease acquisition and release boundary after the Owner Token panic(nil) fixes.

Several Host lease callbacks were still protected by `recover() != nil`. Under `GODEBUG=panicnil=1`, a Host callback can execute `panic(nil)` while `recover()` returns nil. The old checks could therefore mistake a failed callback for normal completion and lose a cleanup obligation.

Changes in `internal/interpreter/host_argument_lease.go`:

- `acquireHostArgumentLeases` now uses an independent completion flag. A panic(nil) during a later acquisition is wrapped as `HostArgumentLeaseAcquirePanicError`, and previously acquired leases are released or retained for retry.
- `callHostLeaseRelease` now treats every non-completed callback as a panic, including panic(nil), and returns a retryable callback error.
- `safeHostErrorMessage` and `safeHostPanicMessage` use completion flags so formatter panics do not escape the diagnostic fallback under legacy panicnil behavior.

## Regression coverage

Added `host_argument_lease_panic_nil_test.go`:

- `TestHostArgumentLeaseReleasePanicNilRemainsRetryable`: release panic(nil) remains an outstanding lease and succeeds on retry.
- `TestHostArgumentLeaseAcquirePanicNilTransfersRollbackToContext`: a later acquisition panic(nil) unwinds an earlier lease; failed rollback is transferred to EvaluationContext and retried during subsequent Close calls.

## Commits

- `448a59bc` — make Host Argument Lease panic handling nil-safe.
- `39b5b151` — add panic(nil) regression coverage.
- `d6229e39` — ensure the context cleanup test exercises multiple retries.

## Validation

No local Go test, race, vet, or gofmt run is claimed. The changes await a successful CI execution.

## Next

Continue the lifecycle audit at the Class Instance boundary: verify reference-lease release, explicit Dispose, Class_Terminate, and context teardown preserve the same retryable obligation under callback panic(nil), ordinary panic, and returned errors.
