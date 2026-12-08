# Host ByRef retry callback panic containment

Date: 2026-12-09

## Change

Explicit `RetryHostByRefCompensation` now converts a panic from a retained Host reference's `Write` callback into `HostByRefCompensationPanicError`, carrying the affected argument index and original panic value.

The pending queue is not mutated until the retry pass has completed. Therefore a callback panic leaves all entries in the queue for a later retry. The retry-in-progress guard is released by defer, allowing a subsequent attempt.

## Regression

Added `TestHostClassByRefCompensationRetryContainsCallbackPanic`. It creates one retained restore, makes the first retry callback panic, verifies the typed error and unchanged pending count, and then verifies a later retry succeeds and drains the queue.

## Boundary

This protects the explicit retry API from leaking a Host callback panic to its caller. It does not claim that the callback had no side effects before panicking; adapters must make the restore operation idempotent or reconcile ambiguous outcomes before retrying.

## Validation

No successful Go 1.23 runner output is available yet. Formatting, full tests, and vet remain pending.
