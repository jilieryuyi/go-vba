# Context-canceled Commit remains a terminal transaction attempt

Date: 2026-12-07

## Change

Added `TestHostProcedureDoesNotRollbackWhenCommitReturnsContextCanceled` to the Host transaction integration tests.

The regression makes the adapter return `context.Canceled` from Commit while the caller's invocation context itself remains live. It verifies:

- Begin and Commit are each invoked once.
- Rollback is not invoked after Commit has started, because Commit is a terminal attempt even when it returns an error.
- Close is invoked exactly once.
- The definite failed Commit leaves the Host value unchanged.
- The original cancellation cause remains discoverable through `errors.Is`.

This distinguishes cancellation reported by the adapter during Commit from cancellation observed before Commit, where the active transaction may still be rolled back.

## Verification

Test commit: `fac5681baf5f43176276ded0cc55316005c76ac0`.

Execution is pending. Recent Actions runs have failed before runner assignment (empty job steps); no compilation, test, race, or vet pass is claimed.
