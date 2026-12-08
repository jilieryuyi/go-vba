# Optional Variant ByRef default behavior in Property Let

Date: 2026-12-08

## Change

Added `internal/interpreter/property_let_optional_byref_variant_default_test.go`.

The regression test distinguishes an omitted Optional Variant ByRef parameter with a declared default from a supplied caller argument:

- The omitted default is evaluated and mutated as callee-local storage; the caller has no cell to alias.
- A supplied variable remains a true ByRef argument and receives the accessor's mutation.

This complements the Missing-state tests: Optional Variant without a default receives Missing, while Optional Variant with a default receives the evaluated default.

Commit: `141c9578e85b672bd81d8ef21f4e9ab283c7c9dc`.

## Validation

Not compiled or executed in this environment. The repository's recent Actions jobs have completed as failures with no job steps, indicating no usable runner execution/logs; this is not evidence of a source-level test failure or success.

## Next

Extend the default-versus-supplied ByRef matrix to Property Set and Property Get, then validate the combined accessor tests on a functioning Go 1.23 runner.
