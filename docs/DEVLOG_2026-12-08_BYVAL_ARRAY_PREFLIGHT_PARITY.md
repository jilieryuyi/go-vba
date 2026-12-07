# 2026-12-08 — ByVal array marker preflight parity

## Defect

The argument planner rejected ByVal arrays when explicit dimensions were present, but it did not inspect the AST's `IsArray` marker. Registration and the final binding executor already checked that marker, so a stale or mutated declaration could pass the side-effect-free preflight and fail only after supplied expressions had started evaluating.

## Fix

The shared source/Host argument planner now rejects a ByVal parameter when either `IsArray` is set or explicit dimensions are present. This keeps preflight behavior aligned with declaration validation and the final binding boundary.

## Regression coverage

- Planner-level test for `IsArray: true` without explicit dimensions.
- End-to-end interpreter test mutates a registered parameter declaration to an invalid ByVal array marker, invokes the procedure with a side-effecting argument, and asserts that the call is rejected before the side effect runs.

## Verification

Changes are committed. GitHub Actions have repeatedly failed before runner allocation (`runner_id=0`, no steps); compilation and test execution remain unverified.
