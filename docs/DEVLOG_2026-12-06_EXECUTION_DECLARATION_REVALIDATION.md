# Revalidate procedure declarations at argument execution — 2026-12-06

## Change

The source-level argument executor now invokes the shared `validateProcedureParameters` declaration validator immediately before planning or evaluating supplied expressions. It also verifies that the caller-provided ParamArray index matches the declaration-derived index.

This aligns the source executor with the Host Automation entry point. Invalid declaration states—including duplicate parameter names, invalid passing modes, Optional ordering/default violations, and malformed ParamArray declarations—cannot bypass registration-time checks and reach expression evaluation.

## Regression coverage

- A deliberately malformed declaration with case-insensitive duplicate parameter names is rejected before a side-effecting argument expression executes.
- A stale/missing ParamArray index is rejected at the execution boundary.

## Verification

Committed to `main`. The latest workflow history has been failing before runner allocation; no test-pass claim is made until CI executes the jobs.
