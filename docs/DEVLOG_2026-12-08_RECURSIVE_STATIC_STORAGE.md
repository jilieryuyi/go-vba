# Recursive Static-local storage coverage

## Change

Added `internal/interpreter/procedure_static_recursive_storage_test.go` with two language-level regression tests:

- Recursive activations of one Function share the procedure's Static local cell, and that cell persists across later invocations.
- Two procedures declaring a Static local with the same identifier own independent persistent cells.
- A deepest recursive error unwinds all active frames without discarding completed Static writes; a later invocation observes the accumulated value.

The tests execute normal VBA expressions through `EvaluationContext.Evaluate`, rather than calling the procedure implementation directly. This exercises parsing, procedure resolution, recursive activation setup, Static storage selection, and function return propagation together.

## Additional reset-boundary regression

Added `TestStaticResetRejectedDuringProcedureExecution` for both `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals`. A builtin invoked from inside a procedure attempts the reset; the test requires `ErrResetDuringExecution`, then invokes the same procedure again and verifies its Static counter continues from 1 to 2.

## Validation

Authored and committed; not executed yet. The latest CI history has shown runner allocation failures (`runner_id=0`, empty steps). Do not treat the test as passing until a real Go runner executes it.
