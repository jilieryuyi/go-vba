# Cleanup event-history validation and ownership model

Date: 2026-12-11

## Implementation

- CleanupDependencyRegistry.Validate now checks that retained lifecycle events stay within the configured bounded window, have nonzero strictly increasing sequence numbers, do not exceed the registry's latest sequence, and do not claim sequence exhaustion before MaxUint64.
- Added cleanup_dependency_event_validation_test.go covering zero, duplicate, decreasing, future, over-limit, and premature-exhaustion corruption, plus a valid rolling event window.
- Extended cleanup_dependency_model_test.go with 4,000 deterministic operations against an independent owner ledger: registration, unconditional transfer, expected-owner transfer, stale-owner rejection, and completion. Every operation checks owner counts, pending count, and registry validation.

## Commits

- ed7fd4212eef0a426aa2bacd3a926a15666a54f7 — validate event-history invariants.
- 631bd4ca5d94d9d2b74ee6c8b85eebfce964a5d5 — add event validation tests.
- 3c7dde7bd9741ea2ed595b9f889b9ef34bdea932 — add ownership reference model.
- ce00998f948e9cac31ab91f11f04f51a54b405c2 — include completion in model operations.
- 7f372244aa12875faf0cafcf07203c58d975c5df — strengthen sequence corruption cases.
- a2d3508aed42d26d41d8804274467104d6608b2e — correct test imports.

## Validation

Not executed locally. Do not infer formatting, compilation, unit-test, or race-test success from these commits. CI must provide actual job steps and logs before marking the work verified.

## Next

- Run focused cleanup dependency tests and full Go 1.23 checks on an available runner.
- Add invariant checks for diagnostic event sequence counters and exercise MaxUint64 boundaries under the validator.
- Continue auditing Context.Close retry ownership and callback reentrancy.
