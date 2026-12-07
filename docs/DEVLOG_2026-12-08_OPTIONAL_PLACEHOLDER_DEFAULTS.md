# 2026-12-08 — Omitted Optional placeholder semantics

## Defect

A source-level Missing placeholder was treated as a runtime Missing value immediately. That is only correct for an Optional Variant with no declared default. For an Optional parameter with a default expression, a placeholder such as `CallProc(, 7)` means the argument is omitted and the declaration default must be evaluated.

The old behavior also rejected a typed Optional parameter with a default when a placeholder was used, because it applied the Optional Variant-only rule unconditionally.

## Fix

- Argument planning now accepts a Missing placeholder for any Optional parameter with a default; Optional Variant without a default remains the only no-default omission form.
- Execution treats the placeholder as an unassigned slot and delegates initialization to the same optional binder used for entirely omitted trailing parameters.
- The binder therefore evaluates defaults in the procedure owner's declaration scope and preserves Missing only for Optional Variant declarations without defaults.

## Regression coverage

- A middle omitted Optional Long uses its declared default while a later positional argument binds to the next parameter.
- An Optional Variant with a default returns that default rather than Missing.
- An Optional Variant without a default retains Missing when omitted by placeholder.
- Planner tests accept typed Optional parameters with defaults and reject typed Optional parameters without defaults.

## Verification

Commit created. CI execution must be checked independently; no test success is claimed until a runner executes the workflow.
