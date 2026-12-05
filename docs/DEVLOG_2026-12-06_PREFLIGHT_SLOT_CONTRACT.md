# Harden argument slot preflight contracts — 2026-12-06

## Change

The required-parameter preflight now independently validates the complete slot contract instead of assuming every position came from the canonical planner:

- only `-1` represents a ParamArray element, and it is invalid without a declared ParamArray;
- the declared ParamArray index must match the supplied index, occur at most once, and be the final parameter;
- ordinary slots cannot target a ParamArray declaration;
- positions below `-1`, out-of-range positions, and duplicate fixed slots are rejected.

This keeps preflight safe when called directly or reused by future call paths, and ensures malformed plans fail before expression evaluation.

## Tests

Added regression cases for invalid negative positions, variadic slots without ParamArray, duplicate fixed slots, direct ParamArray slot assignment, and a missing ParamArray index.

## Verification

CI has recently failed before runner allocation (`runner_id=0`, no steps executed). This change is committed, but no CI pass is claimed.
