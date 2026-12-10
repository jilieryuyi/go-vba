# Reject declarations from Environment Release callbacks

Date: 2026-12-11

## Regression added

Added `TestEnvironmentCloseRejectsDeclarationFromReleaseCallback` in `internal/interpreter/environment_close_rejects_reentrant_declare_test.go`.

The test gives an Environment an owned object whose Release callback attempts to declare a new variable in the same Environment while teardown is active. The first Release attempt deliberately fails; the next Close retries and succeeds.

Assertions cover:
- each Release callback invocation is rejected with `ErrEnvironmentClosed` when it attempts Declare;
- no late variable is inserted during either the initial cleanup attempt or its retry;
- a failed Close does not mark the Environment complete;
- the pending object Release is retried exactly once on the next Close;
- the Environment completes only after cleanup succeeds.

This verifies both the teardown admission boundary and its persistence across retryable cleanup failure. It complements the declaration-clone regression, which verifies that Close cannot pass an operation admitted before teardown.

## Commits

- `cd16a5dc4ed04f363f8fee875f78f0165d89ab76` — initial reentrant declaration regression.
- `10c002af21ed861a3ea2b73c7ee9f10e749daf4e` — extend regression to failed Release and Close retry.
- `8c227e6fb8837319b97d33c8e9d2bf41886e669f` — initial development record.

## Validation

Not run locally. GitHub Actions runs for recent commits report failure but expose no job steps or downloadable logs through the available GitHub API response. Do not treat this test as verified until a runner produces test output.
