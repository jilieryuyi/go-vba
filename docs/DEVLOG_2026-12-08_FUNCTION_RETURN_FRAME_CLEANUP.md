# 2026-12-08 — Function return cleanup after activation teardown failure

## Production fix

Updated `EvaluationContext.invokeProcedureDeclaration` in `internal/interpreter/context.go`.

A Function or Property Get clones its return value before the activation frame closes. The deferred frame cleanup can still fail afterward (for example, a local object's Host Release callback fails). Before this change, the named return value remained populated even though the invocation returned an error. Callers correctly treating the error as authoritative could discard the value, leaving its independently cloned object-reference graph without an owner.

The cleanup defer now:

1. Retains the failed activation frame for a later `EvaluationContext.Close` retry.
2. Releases the detached return value because the invocation is no longer successful.
3. Registers that return graph in `pendingVariantCleanup` if its Release fails.
4. Clears the named result before returning the combined cleanup error.

This preserves both obligations independently: the frame's failed local cleanup and the discarded caller-facing result graph.

## Regression coverage

Added `TestFunctionReturnIsReleasedWhenActivationCleanupFails`. It injects one failure while releasing the Function result cell and another while releasing the detached return graph. It verifies the failed invocation exposes no usable result, both cleanup obligations remain reachable, and `EvaluationContext.Close` retries each failed Release exactly once without repeating successful cleanup.

## Validation

Committed to `main`. GitHub Actions jobs continue to fail before runner allocation (runner ID 0 and zero executed steps). This is not a Go test result. Run the following once a runner is available:

- `gofmt -w internal/interpreter/context.go internal/interpreter/function_object_return_ownership_test.go`
- `go test ./internal/interpreter -run 'TestFunctionReturn(IsReleasedWhenActivationCleanupFails|PartialCloneReleaseFailureIsRetriedByContextClose)$'`
- `go test ./...`
- `go test -race ./...`


## Property Get coverage extension

Added `TestPropertyGetReturnIsReleasedWhenActivationCleanupFails`. It exercises the same post-return activation failure through a Property Get declaration with a Variant array containing two Automation objects. The test checks that the detached Property Get result and the failed activation frame remain separate cleanup obligations, and that context teardown retries both exactly once.


## Recursive Static-local and activation-local isolation

Added `TestRecursiveFunctionSeparatesActivationLocalsFromStaticLocals` in `procedure_test.go`. A recursive Function increments a `Static counter` and an ordinary `Dim localCount` at every depth. The test verifies that the Static counter is shared by active recursive invocations and persists across later calls, while each activation receives its own ordinary local. It also checks that recursion leaves no call-stack or project-execution frames behind.


## Class-instance Static-local isolation

Added `TestClassInstanceStaticLocalsAreIsolatedPerInstance` in `class_runtime_test.go`. Two instances of the same class invoke methods with Static locals, including a recursive method. The test verifies that each instance owns separate persistent storage, recursive calls on one instance share that instance's Static value, different methods do not collide, and call/coordinator depth is restored after all invocations.


## Class-instance Static-local disposal retry

Added `TestClassTerminateRunsOnceWhenStaticLocalReleaseMustBeRetried` in `class_instance_cleanup_test.go`. Unlike the existing field-cleanup retry case, this test creates a real method-level `Static held As Object`, assigns an Automation-style host object to it, and injects a Release failure during instance disposal. It verifies the failed Static environment remains reachable for retry, `Class_Terminate` runs exactly once, the retry completes disposal, and the caller's independent object reference is released separately.
