# Host ByRef lease release serialization

## Defect

`acquireHostArgumentLeases` returned a shared `releaseAll` closure that iterated and rewrote the captured acquired-lease slice without synchronization. Concurrent cleanup paths could invoke the same Host release callback more than once or race the retry queue.

## Change

The release closure now uses a small mutex-protected in-progress state:

- It snapshots the outstanding obligations while holding the mutex.
- It invokes Host callbacks without holding the mutex, avoiding deadlock if an adapter re-enters cleanup.
- A concurrent or re-entrant invocation receives an explicit in-progress error.
- After callbacks finish, only failed obligations are written back, preserving acquisition order for the next LIFO retry.
- Successful callbacks are never repeated after completion.

## Regression

- `TestHostArgumentLeaseReleaseRejectsConcurrentAndReentrantAttempt` blocks the first Host release callback, attempts both concurrent and callback-reentrant release, verifies neither starts a second adapter release, then allows the first release to finish and verifies subsequent cleanup is idempotent.
- `TestHostArgumentLeaseConcurrentReleasePreservesFailedObligationForRetry` injects a transient failure into the in-flight release, verifies an overlapping cleanup attempt cannot consume the obligation, and confirms a later retry succeeds exactly once.

## Validation

The implementation and regression are committed to `main`. CI has not yet reported a run for the latest commits; this change is not marked CI-verified.
