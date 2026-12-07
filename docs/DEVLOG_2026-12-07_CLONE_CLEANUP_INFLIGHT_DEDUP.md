# In-flight Clone Cleanup deduplication

Date: 2026-12-07

## Production change

Updated `internal/runtime/automation_owned_reference.go`:

- Added `inFlightCloneCleanup`, keyed by `*AutomationCloneError` identity.
- When a cleanup pass detaches clone obligations, it marks those identities in-flight before releasing `tx.mu`.
- `enqueueCloneCleanupLocked` now ignores an identity already in-flight, in addition to coalescing identities already queued.
- After callbacks finish, the pass removes the in-flight marks before restoring failed clone obligations. A failed obligation is therefore re-queued exactly once and retains its original sequence number.

This closes the detached-queue gap where a callback could enqueue the very same clone error currently being processed. A successful pass no longer leaves a redundant second cleanup pass; a failed pass still restores the original obligation.

## Regression coverage

Added `internal/runtime/automation_owned_reference_clone_inflight_dedup_test.go`:

1. Successful cleanup callback re-enqueues its own in-flight identity; it is coalesced and all tracking structures drain.
2. Failing cleanup callback re-enqueues its own identity; the in-flight enqueue is coalesced, the failed obligation is restored once, and a later retry completes.

Both cases assert queue, sequence-map, and in-flight-set cardinalities.

## Validation

No local Go toolchain execution was available. CI execution is required to validate compilation and runtime behavior.
