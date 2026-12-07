# 2026-12-07 — Automation partial clone ownership fix

## Runtime change

In `internal/runtime/automation_value.go`, `cloneOwnedAutomationValue` now treats a non-nil result from `CloneAutomationObjectReference` as an acquired resource even when the provider also returns an error.

- If the partial result implements `AutomationOwnedObjectReference`, it is added to the current acquisition rollback list before the provider error is returned.
- If it does not implement the full ownership contract but does implement `Close() error`, it is closed immediately. A failed close is retained in an `AutomationResourceScope` and exposed through `AutomationCloneError` for retry.
- The provider's original error remains in the error chain.

## Regression

`internal/runtime/automation_value_partial_clone_retry_test.go` covers a successful earlier clone followed by a partial clone + error. The partial clone's first Close fails. Assertions cover reverse rollback order, retained cleanup, retry, and idempotence.

Runtime fix commit: `2fbfecc06a1d1cb0b51dc7c9a8bee14202c00553`.
Test commit: `a401046c48b43604fad08d39785f56770d6c5356`.

## Verification

No local Go toolchain execution is available. CI must be inspected for actual runner steps and logs; do not infer a test pass from a workflow badge or a completed run with missing job steps.
