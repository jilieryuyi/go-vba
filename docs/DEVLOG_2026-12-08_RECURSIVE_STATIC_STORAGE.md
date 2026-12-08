# Recursive Static-local storage coverage

## Change

Added `internal/interpreter/procedure_static_recursive_storage_test.go` with two language-level regression tests:

- Recursive activations of one Function share the procedure's Static local cell, and that cell persists across later invocations.
- Two procedures declaring a Static local with the same identifier own independent persistent cells.
- A deepest recursive error unwinds all active frames without discarding completed Static writes; a later invocation observes the accumulated value.

The tests execute normal VBA expressions through `EvaluationContext.Evaluate`, rather than calling the procedure implementation directly. This exercises parsing, procedure resolution, recursive activation setup, Static storage selection, and function return propagation together.

## Additional reset-boundary regression

Added `TestStaticResetRejectedDuringProcedureExecution` for both `ResetModuleStaticLocals` and `ResetAllModuleStaticLocals`. A builtin invoked from inside a procedure attempts the reset; the test requires `ErrResetDuringExecution`, then invokes the same procedure again and verifies its Static counter continues from 1 to 2.

## Class-instance Static ownership regression

Added `internal/interpreter/class_static_instance_isolation_test.go`. Two instances of the same class call the same method, which declares `Static count As Long`. The expected sequence is `first`: 1, 2, 3 and `second`: 1, 2. This verifies method-level Static storage is owned by the class instance rather than shared globally by the class procedure declaration.

## Nested Class_Terminate release regression

Added `internal/interpreter/context_class_terminate_nested_release_test.go`. During `EvaluationContext.Close`, the newer instance's `Class_Terminate` explicitly releases an older instance that is also present in the teardown snapshot. The regression verifies that both terminators run exactly once, the live registry mutation does not skip the remaining snapshot entry, and the registry is empty after successful close.

## Class_Terminate-created instance retention fix

Added `internal/interpreter/context_class_terminate_new_instance_test.go` and updated `EvaluationContext.Close`. A `Class_Terminate` callback may construct a new class instance after Close has captured its initial teardown snapshot. Close now checks the live class-instance registry before marking the context closed. If instances remain, it returns a retryable error and preserves the registry; the next Close takes a fresh snapshot and disposes them. The regression verifies the spawned instance is not silently abandoned and its terminator runs exactly once on retry.

## Nested construction during failed Class_Initialize

Added `internal/interpreter/class_initialize_nested_construction_failure_test.go`. The test constructs a child object from the outer object's `Class_Initialize`, then forces the outer initializer to fail. It verifies that rollback removes the failed outer instance without accidentally disposing the independently constructed child; the child remains registered and receives exactly one `Class_Terminate` when the EvaluationContext is subsequently closed. This captures the ownership boundary between constructor rollback and context-wide cleanup.

## Validation

Authored and committed; not executed yet. The latest CI history has shown runner allocation failures (`runner_id=0`, empty steps). Do not treat the test as passing until a real Go runner executes it.
