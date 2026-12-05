# Qualified module Optional ByRef binding — 2026-12-06

## Change

Added `TestQualifiedModuleOptionalByRefDefaultIsLocalAndSuppliedArgumentAliases` to `internal/interpreter/module_optional_default_integration_test.go`.

The test invokes a Public function in one standard module through a qualified call from another module. Its parameter is `Optional ByRef value As Long = 5`, and the function increments the bound value.

It checks both sides of the VBA binding contract:

- Omitting the argument initializes a callee-local value from the default. The callee returns 6, while the caller module's private `counter` remains 20.
- Supplying the caller's `counter` creates a true ByRef alias. The callee returns 21 and the caller's `counter` is written back as 21.

This covers the real qualified module dispatch path, not just the argument-binding helper.

## Verification

- Code commit: `163f132a`.
- GitHub Actions run `47543912906` was queued/running at the time of this note; its final result must be checked before calling the test verified.
- No local Go test execution was available in this session.
