# Environment clone-cleanup panic recovery and FIFO restoration

Date: 2026-12-10

## Problem covered

Environment.Close detaches the current pending clone-cleanup queue before invoking Host Release callbacks. A callback may re-enter the Environment and enqueue additional cleanup work. If a callback panics after doing so, the detached entry must remain retryable, the callback-enqueued work must remain in the live queue, and the deduplication set must still represent every outstanding handle exactly once.

## Regression

Added `TestEnvironmentCloneCleanupDetachedBatchReconcilesAfterReentrantPanic`.

The test creates three independent pending handles:

1. The first handle is the active detached entry. Its retry callback re-registers the same handle, registers a third distinct handle, and panics.
2. The second handle is already in the detached batch and fails its retry once.
3. The third handle is registered during the first callback and must not be retried in that same detached batch.

## Invariants asserted

- A panic from a Host Release callback is converted into a retryable cleanup error.
- Re-registering the active handle does not duplicate it.
- Callback-enqueued work is not lost when the detached batch is restored.
- Older detached failures are prepended ahead of newer callback-enqueued work.
- The restored queue order is first, second, third (FIFO by original obligation age).
- Every outstanding handle is present in the deduplication set exactly once.
- Environment.Close remains incomplete until all retry obligations drain.
- A subsequent Close releases each outstanding handle and leaves the queue and set empty.

## Validation status

The test and documentation are committed, but the test has not been executed. The latest observed Actions run for the prior main commit failed with job steps and logs unavailable. No compile, focused-test, full-test, race-detector, or vet pass is claimed.

## Next steps

Obtain an actionable Go 1.23 runner and run the focused Environment cleanup tests, the complete test suite, race detector, and vet. Then resume the Host ByRef staged Variant ownership audit for object-bearing values.
