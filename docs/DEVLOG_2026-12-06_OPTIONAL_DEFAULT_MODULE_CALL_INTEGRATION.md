# Qualified module Optional default integration — 2026-12-06

## Change

Added `TestQualifiedModuleOptionalDefaultUsesDeclaringModuleDuringRealCall` in `internal/interpreter/module_optional_default_integration_test.go`.

The regression registers two standard modules with colliding private variable names:

- `OptionalOwner.seed = 40`; its public function has an omitted Optional argument whose default expression is `seed + 2`.
- `OptionalCaller.seed = 7`; its public function calls `OptionalOwner.DefaultValue()` while executing in the caller module.

The expected result is 42, proving the default expression resolves against the procedure's declaring module rather than the caller's same-named variable. Follow-up reads assert both module values remain unchanged (40 and 7), covering restoration of caller execution state as well as correct default resolution.

## Verification status

- Test commit: `d9c29cc0`; follow-up assertion commit: `d64f0816`.
- No local Go execution is available in this session.
- The preceding Actions run `47543362007` failed. Its job metadata did not expose steps or log URLs; direct log retrieval returned a missing-blob error. This does not establish a source-level test failure.
- A later run must be inspected for runner allocation and actionable test output before this regression is marked verified.
