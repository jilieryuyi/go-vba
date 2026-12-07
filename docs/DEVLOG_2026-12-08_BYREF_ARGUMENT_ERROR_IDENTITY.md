# 2026-12-08 — Preserve underlying ByRef argument binding errors

## Finding

When binding an explicitly supplied ByRef argument, `bindProcedureArgumentValue` correctly wrapped an invalid lvalue in `ErrUnsupportedArgument`, but formatted the underlying `resolveLValue` error with `%v`. This discarded its error identity from the returned chain.

As a result, callers could identify that argument binding failed, but could not use `errors.Is` / `errors.As` to inspect the actual cause (for example, an unknown variable or a failing property/lvalue resolver).

## Change

- Changed the wrapper to retain both `ErrUnsupportedArgument` and the original lvalue-resolution error using multiple `%w` verbs.
- Added `TestByRefArgumentPreservesUnderlyingLValueResolutionError`, asserting that both error identities remain discoverable for an unknown ByRef target.

## Verification

- Implementation: `86857853`.
- Regression test: `f07dfc02`.

Execution is pending; no test pass is claimed.
