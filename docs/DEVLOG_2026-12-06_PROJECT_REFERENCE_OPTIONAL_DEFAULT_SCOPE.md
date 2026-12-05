# Project Reference Optional-default scope — 2026-12-06

## Change

Added `TestReferencedProjectOptionalDefaultUsesTargetModuleAfterNestedCall` in `internal/interpreter/project_execution_test.go`.

A referenced library project owns a private module variable `seed = 40`, a public `ReadSeed` function, and a public function whose omitted Optional default is `ReadSeed() + seed`. The consuming project has a shadowing root variable `seed = 7`.

The test invokes the public function through `RegisterProjectReference` and `InvokeReferencedPublicProcedure`. It expects 80, then checks that the caller's variable remains 7 and the target module's state remains 40.

This covers the explicit project-reference bridge and confirms that default expressions are evaluated in the target procedure's declaring module after a nested same-module procedure call.

## Verification

- Test commit: `47bec962d3ef6676a958a7a514f7a0eae62fe0b9`.
- GitHub Actions must be inspected before claiming execution or pass.
- No local Go test execution is claimed.

## Scope

This test exercises the interpreter's project-reference runtime API. It does not claim coverage of COM type-library binding, Office activation, or the full source-level external project resolver.

## CI follow-up

- Actions run `47541338310` was checked after the test commit.
- Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` failed with `runner_id=0`, empty runner names, and zero steps.
- The workflow did not allocate a runner, so the new test was not executed. This is not evidence of a Go compile failure or test assertion failure.
