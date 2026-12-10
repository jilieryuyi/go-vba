# Primary With body error and retryable receiver cleanup failure

Added `TestWithBodyFailurePreservesPrimaryErrorAndRetriesReceiverLeaseCleanup`.

This combines two failures in one scope exit:
1. The With body returns a primary host-side error.
2. Releasing the Property Get receiver's object-reference lease fails once.

The regression test asserts that the returned error tree still exposes the primary body error and reports the cleanup failure, while the receiver lease remains in `pendingVariantCleanup`. It also checks that the pending lease remains a live owner until `EvaluationContext.Close` retries cleanup successfully, after which Retain/Release counts balance.

The case is intentionally stricter than testing cleanup retry alone: cleanup failure must not erase the operation's primary failure, and a failed release must not discard ownership.

## Validation

The test was committed but not run locally in this pass. CI is the available remote signal; its current job diagnostics have not exposed actionable step logs, so no passing result is claimed.
