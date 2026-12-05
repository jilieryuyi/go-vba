# Transactional Static procedure-frame setup

## Runtime change

In `invokeProcedureDeclaration`, initialize and validate a Function/Property Get return slot before calling `procedureStaticEnvironment`. Static-local environments are persistent state; a malformed return declaration must not allocate one when invocation setup fails before the procedure body starts.

After return-slot initialization succeeds, attach the frame to the Static environment as before. Parameter binding remains before both operations.

## Regression coverage

Added `TestInvalidFunctionReturnTypeDoesNotAllocateStaticEnvironment`:

- Registers a Static Function with an unsupported return type.
- Invokes the procedure directly through the defensive invocation boundary.
- Expects frame setup to fail.
- Verifies no Static-local environment was allocated.
- Verifies call depth, call stack, project execution depth, module scope, and variable environment are restored.

## Verification

Local tests were not executed in this environment. CI result for this commit is pending; do not interpret workflow status as test success without runner step logs.


## Follow-up: coordinator reservation precedes Static allocation

The invocation setup now reserves the shared project-execution frame before creating or attaching persistent Static-local storage. If the shared coordinator rejects frame entry, the target procedure's Static storage is not created. This keeps coordinator admission ahead of the first persistent mutation. The change is in commit `1d4795ac`.



## Follow-up: coordinator admission regression

Added `TestCoordinatorAdmissionFailureDoesNotAllocateStaticEnvironment`. It saturates a shared `ProjectExecutionCoordinator`, attempts a Static Function invocation, and verifies `ErrProcedureDepth`, no persistent Static-local allocation, unchanged coordinator depth, and restored caller module/environment. The test is committed as `a08f75cb`. Local execution is still pending.

The coordinator admission regression was extended to restore capacity and invoke the same Static Function again, verifying that the rejected attempt does not poison subsequent valid calls. Test extension commit: `b6271870`.


## Follow-up: rejected admission must not freeze the project graph

Inspection found that `ProjectExecutionCoordinator.enter` sealed the project-reference graph before checking the depth limit. A rejected admission therefore froze configuration despite admitting no frame. The check now runs first; the graph is frozen only after admission succeeds. The regression test asserts that rejected admission leaves the graph unfrozen and that the subsequent successful invocation freezes it. Production fix: `d7ddd118`; regression test: `8a80e099`.


## Follow-up: panic unwinding preserves Static storage

Added `TestStaticFunctionPanicUnwindsFrameAndPreservesStaticLocals`. A one-shot host-registered builtin deliberately panics after a Static Function increments its Static local. The test recovers the host panic, checks procedure-frame restoration, then invokes the same function again and expects the Static local to continue from its prior value. This exercises the deferred cleanup path for an unexpected Go panic rather than a normal VBA error. Test commit: `f7605ead` (with runtime import in `07219760`). Execution remains pending.


## Follow-up: cross-project panic unwinding

Added `TestCrossProjectPanicUnwindsEveryFrameAndPreservesStaticStorage` in `internal/interpreter/project_execution_test.go`. The test builds a caller project and a referenced library project sharing one execution coordinator. A Static caller function invokes a Static target function; a host builtin deliberately panics in the target. After host recovery, both contexts must have restored local procedure state, the shared coordinator must have zero depth and no error frames, and both projects must retain Static storage. A retry verifies execution can continue and the target's Static value advances. Test commit: `e319e204`. Execution remains pending.
