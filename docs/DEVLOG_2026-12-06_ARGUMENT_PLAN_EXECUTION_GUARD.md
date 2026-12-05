# Revalidate argument plans at the execution boundary — 2026-12-06

## Change

`bindPlannedProcedureArguments` now recomputes the canonical source argument positions from the current parameter declarations and supplied syntax before evaluating any expression. It compares every supplied slot with the canonical plan and rejects mismatches as `ErrUnsupportedArgument`.

This makes the planner/executor boundary defensive: an internally stale or corrupted position slice cannot silently redirect values to different parameters, and an inconsistent ParamArray declaration/index cannot reach expression evaluation through a direct executor call.

## Regression coverage

- A deliberately swapped positional plan is rejected before either side-effecting argument expression executes.
- A mismatched ParamArray declaration/index is rejected at the executor boundary.

## Verification

Committed to `main`. CI runner allocation has been failing with `runner_id=0`; no test-pass claim is made until a runner executes the workflow.
