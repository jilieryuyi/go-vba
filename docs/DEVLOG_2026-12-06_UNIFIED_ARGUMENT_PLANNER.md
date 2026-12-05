# Unified source and Host argument planning — 2026-12-06

## Change

Refactored `argument_binding_plan.go` so source-level procedure calls and Host Automation calls normalize their inputs and use one `planArgumentPositions` implementation.

The shared planner now owns:
- case-insensitive named-parameter lookup;
- positional/named ordering and duplicate-slot rejection;
- positional cursor advancement and ParamArray spill slots;
- rejection of named ParamArray arguments and Missing ParamArray elements;
- Optional Variant Missing validation (including the Host-reference restriction);
- ByVal declared-array rejection; and
- required-parameter preflight before expression evaluation.

The source and Host wrappers only translate their input representation into a normalized, side-effect-free input shape. Host calls retain the additional `HasReference` constraint.

## Regression coverage

Added `TestSourceAndHostArgumentPlanningStayInLockstep` to `argument_binding_plan_test.go`. It compares both entry points for mixed fixed/ParamArray calls, named binding, named ParamArray rejection, missing required arguments, and positional-after-named rejection.

## Commits

- `e7c6c4ce` — shared planner implementation.
- `247a58c3` — source/Host parity tests.

## Verification

No local Go execution was available during this change. The code and tests are committed but remain unverified until Go tests run successfully on a runner. Existing Actions runs have reported failures without usable step/log metadata; do not infer a source failure or claim a pass from those runs.
