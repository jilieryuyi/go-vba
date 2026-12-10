# Development status addendum — 2026-12-10 Cross-queue reentrant cleanup

## Change

Added `TestPublicHostTransactionAdapterCloseDrainsCrossQueueReentrantCleanupInSeparatePasses` to `host_argument_stage_array_ownership_test.go`.

The regression constructs two independent pending clone rollback handles and a stage snapshot. During one adapter Close pass:

1. Retrying the first clone rollback releases a lease whose callback registers a pending stage snapshot.
2. Draining that stage snapshot releases another lease whose callback registers a second clone rollback handle.
3. The adapter's reentrant-registration barrier must detect the newly registered clone obligation and refuse to call the underlying Host Close.
4. A subsequent Close drains the remaining clone cleanup, closes Host exactly once, and leaves both queues empty. A third Close remains idempotent.

This covers both directions of queue registration (clone -> stage and stage -> clone) and validates that the close barrier is applied after both cleanup queues have been drained for that pass.

## Commit

- `2be36d0bc18ee77ef6c7f8775b8d785fdd391dfe` — cross-queue reentrant cleanup regression.

## Validation

- GitHub Actions run `48489514638` for code commit `2be36d0` completed with `failure`.
- Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` jobs failed. GitHub's job summary returned no step details, and the job-log download endpoint returned `BlobNotFound`, so the failure cause remains unavailable.
- No local test execution is claimed; no passing status is claimed.
- Race, vet, and Windows runtime behavior remain unverified.

## Next

- Run focused tests and recover actionable CI logs.
- Extend the regression to cover concurrent Close callers and callback registration racing with the close admission barrier.
- Audit whether cleanup registration can occur after the final queue-count barrier but before Host Close starts; if so, tighten synchronization rather than relying only on a point-in-time queue count.
