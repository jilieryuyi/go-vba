# Late-phase cleanup registration regression

## Change

Added `internal/interpreter/context_cleanup_late_phase_enqueue_test.go`.

The test exercises a distinct teardown boundary from same-queue reentrancy: closing the root/current environment occurs after the pending procedure-activation phase. Its owned-object cleanup callback registers a new pending activation at that late phase. The first `Close` must preserve the obligation and refuse to mark the context closed; the next `Close` must drain it exactly once.

Existing coverage already exercises registration during the active Variant and activation cleanup phases. This case specifically covers cross-phase registration after the activation phase has passed.

## Validation

The regression is committed but not executed. Current Actions failures have shown `runner_id=0` and empty step lists, indicating runner allocation failure rather than a Go test result. No passing test claim is made.
