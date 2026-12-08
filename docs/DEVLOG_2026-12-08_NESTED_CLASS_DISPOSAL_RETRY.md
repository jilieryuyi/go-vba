# 2026-12-08 — Nested class disposal retry after Class_Terminate failure

## Change

Added `TestClassDisposalRetriesOwnedChildAfterTerminateFailure` to `internal/interpreter/class_runtime_test.go`.

The test creates a parent whose owned object field is the child's only retained reference. The child raises a VBA error from `Class_Terminate`. Releasing the parent therefore exercises the actual ownership chain:

1. Parent Environment.Close releases its owned child reference.
2. Child Class_Terminate reports an error, but child cleanup completes.
3. The child lease remains retryable and parent Environment.Close reports failure.
4. Parent is not incorrectly marked disposed while that cleanup obligation remains.
5. A second parent release retries the child lease without running Class_Terminate again.
6. Parent disposal completes and repeated release is idempotent.

This checks the contract between Environment.Close, classInstanceReferenceLease.Close, classInstance.dispose, and one-shot lifecycle callbacks.

## Commit

- `096524360a6f3c9165317dd4fcfcaf4f670b95fb`

## Verification

No local Go test or formatter was run. CI results must be checked; no passing result is claimed.
