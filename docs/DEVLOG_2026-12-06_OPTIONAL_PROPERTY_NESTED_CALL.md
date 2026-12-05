# Optional property defaults with nested class calls — 2026-12-06

## Change

Added `TestClassPropertyOptionalDefaultRestoresInstanceAfterNestedMethodCall` to `internal/interpreter/property_optional_default_test.go`.

The class has an instance field `seed`, a nested `ReadSeed()` method, and indexed Property Get/Let accessors. Both accessors declare an omitted Optional index default of `ReadSeed() + seed`.

The test sets the instance field to 40 while the caller has a shadowing `seed = 7`. Property Let stores the supplied value plus the computed default (5 + 80 = 85); Property Get then returns the stored value plus its own computed default (85 + 80 = 165).

This specifically exercises the class Optional binder through both property setter and getter paths, including restoration after a nested method call. It also asserts that caller storage remains 7.

## Verification

- Test commit: `2fa35a172de37902273624cced6263ee5a3e4a88`.
- CI status is checked separately; no local test execution is claimed.
- This is an integration test addition, not a runtime implementation change.
