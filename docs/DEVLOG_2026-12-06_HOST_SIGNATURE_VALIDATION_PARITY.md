# Unify Host and source procedure declaration validation — 2026-12-06

## Change

The Host Automation invocation path previously performed a local, partial ParamArray scan. It now calls `validateProcedureParameters(parameters, true)`, the same declaration-level validator used by source-level procedure calls.

This closes a semantic gap: duplicate parameter names, invalid passing modes, Optional ordering/default rules, and malformed ParamArray declarations are now rejected consistently at both entry points, before Host references are sampled or read.

## Regression test

A registered procedure declaration is deliberately mutated to contain duplicate parameter names. Host invocation must reject the malformed signature with `ErrUnsupportedArgument`.

## Verification

The change is committed to `main`. CI runner allocation has been failing before any job steps execute; no successful test run is claimed.
