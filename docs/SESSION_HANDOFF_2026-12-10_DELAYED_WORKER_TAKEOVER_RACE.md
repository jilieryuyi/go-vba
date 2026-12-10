# Session handoff: delayed worker takeover race

Date: 2026-12-10

## Completed

- Added a concurrency regression that pauses an epoch-1 recovery worker after it enters Host observation.
- Explicitly invalidated the old lease through the supervisor-verification API.
- Acquired epoch 2 and reconciled an externally changed third Host state into a durable Conflict receipt.
- Resumed the stale worker after successor completion.
- Modeled Host-side token/epoch validation at the mutation boundary; stale Apply is rejected.
- Verified the stale worker cannot replace the successor's terminal Conflict receipt.

## Commits

- `c49607c67c81373df16e512e8568df5dbcc99766` — delayed worker race test.
- `c1f2199b33dc7f90d18a07323f3b840df0f4757a` — development log.

Previous takeover conflict regression:
- `6ec9ff2ca33b680b161d6ac2fff5be13d667efb5`

## Validation status

No local Go test execution was available. Check the Actions run triggered by the test commit. Do not claim pass until the Go test job actually allocates a runner and executes the test step.

## Next steps

1. Inspect CI runner allocation and test-step output.
2. Add the corresponding race where the successor observes ExpectedAfter and persists Applied while the old worker is delayed; prove the old worker cannot downgrade or overwrite Applied.
3. Harden custom Lease Store receipt publication: the current generic validator/high-water fallback consists of separate checks and is not atomic. For lease-backed operation, consider requiring the publication-guard capability and failing closed when absent; preserve explicit tests for non-lease standalone stores.
4. Continue reviewing host adapter conformance so token, epoch, idempotency key, and compare-and-apply are enforced atomically by the Host implementation.
