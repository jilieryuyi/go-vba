# 2026-12-04 — Validate signatures at the final invocation boundary

- Added defensive declaration validation at the start of `EvaluationContext.invokeProcedureDeclaration`.
- Call-expression binders already validate signatures, but the invocation function is also reached by internal dispatch paths that can supply pre-bound arguments. Those paths must not rely on every caller having performed the same validation.
- The final boundary now calls `validateProcedureParameters` before switching module scope, allocating a procedure frame, binding arguments, or executing the body. This rejects malformed passing modes and invalid Optional/ParamArray declaration shapes consistently.
- Added a direct-invocation regression that supplies a malformed AST signature and verifies rejection as `ErrUnsupportedArgument`.
- Implementation commit: `e76725d`; regression commit: `12fb4eb`.
- Tests remain unexecuted locally; GitHub Actions has been failing before runner allocation (runner ID 0, no steps). Formatting and all Go test results remain unverified.
