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
