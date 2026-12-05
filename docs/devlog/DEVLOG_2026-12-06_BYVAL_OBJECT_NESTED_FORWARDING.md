# 2026-12-06 — Nested ByVal object reference forwarding

## Coverage added

Added `TestNestedByValObjectForwardingKeepsEachReferenceSlotIndependent` in `internal/interpreter/byval_object_nested_forwarding_test.go`.

The test uses two standard-module procedures, each taking an object parameter ByVal:

- The outer procedure forwards its local object parameter to an inner procedure.
- The inner procedure mutates the shared object's public `Value` member and then sets only its own local parameter to `Nothing`.
- After the inner call returns, the outer procedure mutates the object again through its still-valid local parameter.

Expected result: the caller still holds the object and observes the member value advance from 41 to 43. This checks three distinct slots (caller, outer parameter, inner parameter) while preserving one shared object instance.

## CI status

Workflow run `47572172203` was created for test commit `376f63dd`, but both Linux and Windows jobs again completed as failures without executing any steps. The jobs API reports `steps: null` and `logs_url: null`. No Go test result is available.

## Verification limits

No local Go tests were executed in this pass. The test is committed regression coverage only; it is not claimed to pass. The repeated zero-step failures remain an Actions runner/job startup problem until actionable logs indicate otherwise.

## Next

- Continue to investigate why Actions jobs are terminated before runner assignment.
- Once a runner executes steps, inspect the captured test artifacts and fix any concrete compile/runtime failures.
- Continue interpreter changes only with an executable regression signal.
