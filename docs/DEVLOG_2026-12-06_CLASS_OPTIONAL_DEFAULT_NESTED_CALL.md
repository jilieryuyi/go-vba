# Class Optional defaults across nested method calls — 2026-12-06

## Change

Added `TestClassOptionalDefaultRestoresInstanceAfterNestedMethodCall` in `internal/interpreter/class_arguments_test.go`.

The class instance owns a private `seed` field initialized to 40. A caller-level variable with the same name is 7. The omitted Optional default is `ReadSeed() + seed`, where `ReadSeed` is another method on the same instance.

The expected result is 80. This exercises the re-entrant class path: while evaluating an omitted default, the runtime invokes a sibling method, then must restore the original instance field environment and current object before evaluating the remaining expression.

The test also checks that caller storage remains 7 and that an explicitly supplied Optional argument bypasses default evaluation.

## Verification

- Test commit: `65ed412ab414a78cafb5ecff03a527e4710e2c02`.
- GitHub Actions status must be inspected separately. No local test execution is claimed.
- This is test coverage; it does not change runtime behavior.

## Next

- Add equivalent tests for cross-project Optional defaults through a registered Project Reference.
- Test nested class-to-project calls and error-path restoration.
- Keep Office integration in the adapter layer; this work targets the standalone VBA interpreter.
