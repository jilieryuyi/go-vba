# Context clone rollback detached-batch panic handoff — 2026-12-10

## Scope

Added `internal/interpreter/context_clone_rollback_batch_panic_handoff_test.go` to cover the EvaluationContext-level clone rollback queue, complementing the Environment-level regression.

## Scenario and invariants

- Two independent partial object-reference clone transactions produce retryable rollback handles.
- The older handle is retained by EvaluationContext first.
- While Close retries the detached older batch, its Release callback hands the same handle back (which must deduplicate), hands off the distinct second handle, and panics.
- The panic must be converted to a retryable cleanup error.
- The older failed entry must be restored ahead of the callback-enqueued entry.
- The older entry must retain its original dependency token identity; the new handle must have a separate token.
- A later Close must retry each remaining leaf exactly once and complete the context with no pending queue entries or dependency tokens.

## Validation status

The test has been committed but not executed in this workflow. GitHub Actions has recently failed before runner steps were available; do not infer a pass. Required validation: gofmt, focused test, full Go 1.23 suite, race detector, and vet.
