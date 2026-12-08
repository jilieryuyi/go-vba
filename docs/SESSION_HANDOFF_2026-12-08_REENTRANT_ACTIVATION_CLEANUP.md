# Session handoff — reentrant activation cleanup (2026-12-08)

## Current change

- `internal/interpreter/procedure_frame_cleanup_reentrant_enqueue_test.go` covers a Release callback registering another pending procedure activation while `EvaluationContext.Close` drains a detached activation batch.
- It verifies the new queue entry survives, prevents premature `closed=true`, and is released exactly once by the next Close call.

## Validation

The test has not been executed. GitHub Actions has repeatedly failed with runner allocation failures (`runner_id=0`, empty step lists). Check the latest workflow run for an actual allocated runner before making validation claims.

## Next work

1. Validate this test on Linux and Windows when runners are available.
2. Continue testing cleanup callback reentrancy across the remaining queue types without duplicating the existing transaction/enumerator/lease tests.
3. Review whether cleanup callbacks can register obligations in a queue whose phase has already passed; the final pending-queue guard must keep the context retryable.
4. Continue ByRef and Static lifetime work after lifecycle queue behavior has executable evidence.

## Architecture boundary

Keep GoVBA focused on VBA language/runtime behavior. Office-specific document semantics remain behind the Host Adapter and the user's existing Go Office kernel.
