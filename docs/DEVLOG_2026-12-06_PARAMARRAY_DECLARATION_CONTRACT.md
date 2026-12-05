# Validate the ParamArray declaration/index contract before argument evaluation — 2026-12-06

## Change

The shared source/Host argument planner now verifies that the supplied ParamArray index exactly matches the procedure declaration:

- no ParamArray declaration requires index `-1`;
- exactly one declared ParamArray requires its exact zero-based parameter index;
- multiple ParamArray declarations are rejected;
- ParamArray must be the final declared parameter.

This closes a preflight gap where a stale or inconsistent index could classify ordinary parameters as variadic, or defer a malformed declaration failure until argument binding had already evaluated expressions.

## Regression coverage

Added planner tests for mismatched indexes, missing indexes, duplicate declarations, non-final ParamArray declarations, and the valid final-parameter case.

## Verification

Committed to `main`. CI status is checked separately; a workflow that fails before runner allocation is not evidence of a source test failure.
