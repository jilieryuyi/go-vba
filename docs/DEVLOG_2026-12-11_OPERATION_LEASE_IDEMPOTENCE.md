# Idempotent EvaluationContext operation leases

## Defect

Both `beginOperation` and `beginExternalOperation` returned an unguarded release closure. Calling the same closure more than once decremented the shared `activeOperations` counter more than once. If another operation was still active, the duplicate release could consume that other operation's accounting slot and allow `Close` to proceed while work was still in flight.

## Change

Each acquired lease now owns a `sync.Once` guard. Its release closure decrements the counter at most once, while preserving the existing short critical section under `operationMu`. Internal and external operation admission remain distinct.

## Regression coverage

`TestOperationLeaseReleaseIsIdempotent` covers both lease acquisition paths. It concurrently invokes one release closure 32 times while a second lease remains active, verifies the active count remains one, verifies `Close` is still rejected, then releases the second lease and verifies teardown succeeds.

## Validation status

The fix and regression are committed to `main`. A GitHub Actions run has not yet appeared for the latest commit at the time of this record. Do not treat this as CI-verified until the Go and Windows Automation jobs complete successfully.
