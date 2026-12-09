# Development status addendum — independent retries for multiple Static scopes

Date: 2026-12-09

## Change

Added `class_static_teardown_batch_retry_test.go` to exercise multiple procedure-Static child Environments owned by one class instance.

The regression verifies:

- Static scopes are closed in deterministic reverse-key order, independent of Go map iteration.
- A failure in one child does not prevent later siblings from being cleaned up.
- Successfully closed siblings are removed from the instance and are not closed again on retry.
- Only the failed child remains attached for a subsequent disposal attempt.
- The parent field Environment remains alive until every child has completed.
- The retry closes the retained child before releasing the parent fields.
- The instance becomes disposed only after the entire child-to-parent teardown succeeds.

No runtime implementation was changed because the current teardown loop already satisfies these invariants; this batch expands the regression matrix around that contract.

## Validation

The test and this note are committed to `main`. The preceding GitHub Actions run returned failures for both jobs with no step details (`steps: null`), so it does not establish whether compilation or tests ran. A passing test result is not claimed.

## Next

Exercise reentrant callbacks across multiple Static siblings, including a callback that attempts to release the class instance while a child scope is closing. Keep teardown non-blocking and ensure the disposal guard rejects reentry without losing retry state.
