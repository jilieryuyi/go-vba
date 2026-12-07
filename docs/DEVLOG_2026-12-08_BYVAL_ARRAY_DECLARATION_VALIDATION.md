# 2026-12-08 — Reject ByVal array parameters at declaration validation

## Finding

The shared procedure-signature validator accepted ordinary `ByVal` array parameters. The call planner rejected a supplied argument later, but this was too late and incomplete: an omitted Optional slot or an internal/pre-bound invocation could pass through declaration validation without the signature-level rule being enforced consistently.

The existing planner already documented the language rule: VBA array parameters are aliases to caller storage; value isolation requires a Variant parameter.

## Change

- Moved the ByVal-array declaration rule into `validateProcedureParameters`, the shared signature-validation boundary used by registration and invocation.
- Check both AST representations: `IsArray` and explicit dimension declarations.
- Preserve valid `ByRef` array parameters and the special final `ByVal Variant ParamArray` declaration.
- Added focused tests for both array-shape representations and the two valid cases.

Added a registration-level regression, `TestRegisterModuleRejectsByValArrayProcedureSignature`, to verify invalid declarations are rejected before any call occurs.

## Verification

- Implementation: `e7a33852`.
- Regression tests: `ef2249f6`.

CI execution is pending; no test pass is claimed.
