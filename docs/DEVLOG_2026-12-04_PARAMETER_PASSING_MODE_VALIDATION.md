# 2026-12-04 — Parameter passing-mode declaration validation

- Hardened `validateProcedureParameters` so every non-ParamArray parameter must use one of the only supported AST passing modes: `ast.ByRef` or `ast.ByVal`.
- The check applies equally to required and Optional parameters. Previously an externally constructed or malformed AST could carry an out-of-range `PassingMode` value and pass declaration-level validation, with the eventual failure deferred until argument binding (or, for omitted Optional parameters, take a different binding path).
- ParamArray remains separately constrained to the final, required, ByVal Variant parameter.
- Added regression coverage for invalid modes on required and Optional parameters and positive checks for explicit ByRef/ByVal.
- Implementation commit: `db8ee90`; tests commit: `86bfed2`.
- No local Go execution is available. Formatting, package tests, full tests, and vet remain unverified pending a functioning CI runner.
