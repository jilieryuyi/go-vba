# Shared procedure argument execution binder — 2026-12-06

## Change

Extracted source-call argument execution from `EvaluationContext.evaluateCallAt` into `bindPlannedProcedureArguments` in `internal/interpreter/argument_binding_execute.go`.

The call path is now explicitly split into two phases:

1. `planProcedureArgumentPositions` validates the complete call shape before any user expression runs.
2. `bindPlannedProcedureArguments` evaluates explicit expressions in source order, stores each result in its planned parameter slot, preserves ByRef lvalue cells, packs ParamArray elements into a Variant array, and evaluates omitted Optional defaults in the declaring module scope.

The evaluator no longer duplicates required-argument count checks and slot-filling logic outside the planner/binder. The execution binder also rejects malformed negative positions defensively.

## Regression coverage

Added tests in `argument_value_binding_test.go`:
- planned ByRef slots retain caller storage while ParamArray is packed as a value array;
- explicit arguments evaluate before omitted Optional defaults, preserving source-order side effects.

Existing integration tests continue to cover multi-level ByRef forwarding, Missing, ParamArray bounds, and qualified-module Optional defaults.

## Commits

- `e0a07570` — route call-site execution through the shared binder.
- `0488ebbb` — add the execution binder.
- `1688eb89` — add binder regression tests.
- `4b771870` — reject malformed negative binding positions.

## Verification

Actions run `47545171295` reports both Go 1.23 jobs failed, but each job exposes `steps: null` and `logs_url: null`. No actionable output is available and no local Go execution was available. The changes are committed but not verified; do not describe the tests as passing.
