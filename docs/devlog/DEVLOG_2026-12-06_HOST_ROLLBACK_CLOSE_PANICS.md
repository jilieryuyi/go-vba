# Host transaction Rollback and Close panic cleanup

## Change

Added `TestHostProcedureRollbackPanicStillClosesAndPreservesExecutionError`.

The test forces VBA execution to fail after Host transaction staging, then makes both adapter `Rollback` and `Close` panic. It verifies:
- The original VBA execution error remains visible.
- Both cleanup panic diagnostics remain visible.
- The transaction lifecycle is Begin=1, Commit=0, Rollback=1, Close=1.
- Host values remain at their pre-invocation snapshot.
- The prior module context and invocation reentrancy guard are restored.

The atomic transaction test double now increments its Rollback invocation counter before injecting a panic. This records the attempted callback accurately even when the callback does not return.

Existing array transaction panic coverage already exercises StageArray + Rollback + Close panic aggregation; this new test covers the scalar execution-failure path.

## Verification

Committed to `main`. No successful Go test or CI result is confirmed for this change yet.
