# Standard-module Optional default scope integration — 2026-12-06

## Change

Added two integration tests to `internal/interpreter/standard_procedure_argument_integration_test.go`:

- `TestStandardProcedureOptionalDefaultUsesDeclaringModuleVariableScope` verifies successful evaluation against a module-level variable when the caller has a same-named root variable.
- `TestStandardProcedureOptionalDefaultErrorRestoresCallerScope` forces a default-expression resolution error and verifies that `Variables` and `currentModule` return to the caller state.

The test exercises a real standard-module procedure call rather than invoking the binding helper directly:

- The declaring standard module owns a module-level `seed` variable.
- A module procedure initializes that variable to 40.
- The caller's root scope declares a same-named `seed` with value 7.
- The omitted Optional default is `seed + 2`.
- The call must return 42, preserve the caller's value 7, and leave the declaring module's value at 40.

This complements the existing constant-scope test and the class-instance Optional-default scope tests. It checks the actual invocation route, name shadowing, and restoration of caller-visible state.

## Verification

- Code commits: `5395a17141489202aba1d4e4df75332e160042dd` (module-variable scope) and `cb285536dec65e0f133f38c1004abbc5ee639a46` (error-path restoration).
- Actions run `47540878066` for the first test commit completed with `failure`; both job summaries returned `steps=null`, so there is no compiler or test output to diagnose. No run was returned yet for the follow-up error-path test commit. Neither test has been verified as executed.
- No local `go test` execution was available in this workflow; do not report the new test as passing until CI actually runs it.
- Recent Actions runs show the same pre-execution failure pattern (jobs without step summaries; earlier runs explicitly reported `runner_id=0`). Treat this as an infrastructure/runner blocker, not evidence of a Go compile or assertion failure.

## Next

1. Check whether the new integration test is actually executed by Actions; distinguish runner-allocation failures from test failures.
2. Add equivalent scope coverage for referenced/project modules and nested procedure calls where declaration ownership differs from the active caller.
3. Review restoration of `Variables`, `Options`, and `currentModule` on evaluation errors and panics; keep restoration guaranteed by defer.
4. Continue the VBA runtime roadmap. Office object-model integration remains deferred to the host-adapter layer and must not duplicate the existing Go Office kernel.
