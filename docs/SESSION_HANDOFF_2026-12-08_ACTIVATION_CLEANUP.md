# Session handoff — procedure activation cleanup aggregation (2026-12-08)

## Current change

- Regression file: `internal/interpreter/procedure_frame_cleanup_aggregate_retry_test.go`.
- Covers two retained procedure activation frames with independent teardown failures: an ordinary Release error and an error-valued Release panic.
- Requires the first `EvaluationContext.Close` to visit both frames, aggregate discoverable errors, and retain both frames.
- Requires a later `Close` to retry each obligation and complete without duplicate release.
- Test has not been executed locally; CI must be inspected before claiming validation.

## Architecture boundary

This remains generic VBA interpreter/runtime lifecycle work. Do not add an Office object model or duplicate the user's existing Go Office document kernel. Office-specific behavior remains behind the Host Adapter boundary.

## Next work

1. Inspect the regression's CI run and obtain usable Linux/Windows job logs.
2. If the runner is unavailable, report validation as blocked rather than infer a source failure.
3. Continue activation teardown coverage with mixed ordinary errors, error-valued panics, non-error panic payloads, and `panic(nil)`, while preserving reverse acquisition order and retry idempotence.
4. Resume the broader P10 Host Adapter acceptance work only after cleanup behavior has executable evidence.
