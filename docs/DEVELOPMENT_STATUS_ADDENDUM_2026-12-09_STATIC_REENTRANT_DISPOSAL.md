# Development status addendum — reentrant ReleaseObject during Static teardown

Date: 2026-12-09

## Change

Added `class_static_reentrant_disposal_test.go` to verify the class-instance disposal guard under a same-goroutine Host-style cleanup callback.

The test creates a procedure-Static child Environment whose owned object's `Close` callback calls `EvaluationContext.ReleaseObject` on the same class instance while the outer ReleaseObject is already disposing it.

Assertions cover:

- Reentrant ReleaseObject returns `ErrClassInstanceDisposalInProgress` immediately instead of deadlocking or reporting false success.
- The callback is invoked once and the Static resource is released exactly once.
- The outer disposal retains ownership of the teardown transaction and completes child-before-parent cleanup.
- The instance is marked disposed only after both Static and field Environments have completed.
- The EvaluationContext can subsequently close cleanly.

This is a regression test for the existing `classInstance.dispose` guard; no production behavior was changed.

## Validation

Committed to `main`. The current editing session does not provide a local Go test runner. GitHub Actions status must be checked separately; no test pass is claimed by this note.

## Next

Extend this coverage to concurrent ReleaseObject attempts and reference-lease Close racing with explicit disposal. Verify that a rejected competing attempt retains its lease/retry handle and that no reference count is decremented twice.
