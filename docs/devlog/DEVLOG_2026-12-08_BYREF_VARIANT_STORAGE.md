# Development log — 2026-12-08: Variant storage and typed ByRef parameters

## Change

- Tightened scalar typed-ByRef validation in `internal/interpreter/context.go`.
- An explicitly declared Variant storage cell is no longer accepted as a direct ByRef argument for a typed scalar parameter merely because it has no concrete `declaredKind`.
- The rejection reports the actual storage type as Variant and occurs before the procedure body executes.
- Parenthesized ByRef expressions retain their existing forced-ByVal path: the expression is evaluated, converted to the parameter type, and stored in a callee-local temporary.

## Regression coverage

Added `internal/interpreter/procedure_byref_variant_storage_test.go`:

1. Direct Variant-to-Integer ByRef is rejected.
2. The caller's Variant remains unchanged after rejection.
3. The callee body does not run on the rejected call.
4. Parenthesized Variant-to-Integer succeeds through a converted temporary.
5. The original Variant remains unchanged after the callee mutates that temporary.

## Compatibility reference

Microsoft Learn, “ByRef argument type mismatch” documents the precise-type requirement and demonstrates passing a Variant to an Integer parameter by enclosing the argument in its own parentheses. The example also specifies that the fractional portion is rounded and the original Variant retains its value.

## Validation

- Static review completed against the existing typed scalar, fixed-string, object/interface, enum, UDT, and array ByRef validation branches.
- Go tests have not been executed in this environment. GitHub Actions status must be checked separately; do not infer test success from a commit.
- This change is scoped to the VBA runtime and does not add Office object-model behavior.

## Commits

- Runtime: `03ce0ca8b95f0489166655a67f74a12dfe04b943`
- Regression tests: `83aaf9a388bc09c7fb01a4ac753fba749bfc4f7f`
