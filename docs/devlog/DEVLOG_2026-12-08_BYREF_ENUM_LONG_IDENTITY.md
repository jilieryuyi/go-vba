# Development log — 2026-12-08: Enum identity in scalar ByRef binding

## Change

A VBA Enum is represented by a Long-compatible runtime value, but its declaration identity remains part of the variable's declared type. Scalar ByRef binding now rejects an Enum storage cell when the formal parameter is a plain Long. Enum-to-Enum calls continue to use the existing name and declaration-identity check.

The check runs during argument binding, before the callee body is entered. A rejected call does not mutate the caller's Enum variable.

## Regression coverage

Added `TestEnumByRefRejectsPlainLongParameter` to `internal/interpreter/enum_type_identity_test.go`:

- caller declares a public Enum variable;
- callee accepts a plain Long ByRef parameter;
- passing the Enum variable is rejected;
- the caller's Enum value remains unchanged.

Existing cross-module tests continue to cover acceptance of the same shared Public Enum declaration and rejection of same-named private declarations from different modules.

## Scope

This is a VBA declared-type identity rule in the interpreter. It does not change Variant numeric conversion, ByVal Enum value semantics, or the Office host integration layer.

## Validation

The code and test have been committed, but Go tests have not been executed in this environment. CI status must be checked independently.
