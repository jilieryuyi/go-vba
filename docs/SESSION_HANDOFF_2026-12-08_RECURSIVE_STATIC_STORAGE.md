# Session handoff — recursive Static storage (2026-12-08)

## Latest work

`internal/interpreter/procedure_static_recursive_storage_test.go` adds two end-to-end language tests:

1. `CountRecursiveStatic` increments a Static local from nested recursive activations and proves the same storage persists over later calls.
2. `FirstStaticOwner` and `SecondStaticOwner` each declare `Static value`; their values must evolve independently (1, 10, 2, 20).
3. `RecursiveStaticFailure` raises an error in its deepest activation; completed Static increments must survive unwind and be visible to the next call.

The tests use `EvaluationContext.Evaluate` to exercise the normal VBA call path.

4. `TestStaticResetRejectedDuringProcedureExecution` covers both reset APIs from a builtin called inside the active procedure and confirms the Static cell remains usable for the next call.

5. `TestClassMethodStaticLocalsAreIsolatedPerInstance` verifies that two instances calling the same class method maintain separate persistent Static counters.

6. `TestEvaluationContextCloseHandlesNestedClassTerminateRelease` covers reentrant explicit release of an older class instance from a newer instance's `Class_Terminate` during context shutdown.

7. `TestEvaluationContextCloseRetainsInstanceCreatedByClassTerminate` verifies that an instance created from `Class_Terminate` after the initial teardown snapshot remains registered and is disposed by a subsequent Close retry.

8. `TestFailedClassInitializeRetainsNestedInstanceForContextTeardown` verifies that a nested object created during a failed outer `Class_Initialize` remains independently registered and is terminated exactly once by a later context Close.

## Validation

Not executed. Check CI for allocated runners and actual test steps. Previous runs have failed before execution with `runner_id=0`.

## Next work

- Execute focused Static tests, then the complete Go suite and race/vet checks.
- Extend Static lifetime coverage to nested procedure callbacks and module reset while recursive calls have unwound.
- Continue ByRef ownership and Host Adapter integration only after validating these language semantics.

## Architecture boundary

GoVBA implements VBA runtime semantics. The user's existing Go Office kernel remains the document/application engine; integration belongs in a Host Adapter.
