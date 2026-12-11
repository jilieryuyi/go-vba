# Unsubscribe reentry during an in-flight STA Invoke — 2026-12-11

Added `TestNativeAutomationEventUnsubscribeReentryDuringInFlightSTAInvoke`.

The regression starts a real `NativeAutomationSTA`, advises a native event sink to a fake connection point, and invokes the sink from a worker. The event handler is dispatched synchronously onto the owning STA. While that callback is active, a separate goroutine begins unsubscribe and blocks waiting for STA cleanup. The callback then re-enters the same unsubscribe closure.

The test asserts that reentrant close is rejected promptly with the in-progress error rather than blocking the STA, that the external teardown completes after the callback returns, and that the subscription cookie, connection point, and sink are all released. This covers the deadlock interleaving at the event-sink/STA boundary, while still using controlled COM test seams rather than an external Office server.

## Commit

- `c089b45365ddb26e3416bf2aa4e6f64d9e2e915a`

## Validation

Not executed locally. The latest available Actions run #22844 (`48712228568`) failed both jobs, returned null step summaries, and its job-log download returned BlobNotFound. The new regression must be run on Windows before it can be marked passing.

## Next

- Run this focused regression on a Windows runner.
- Run the full Go 1.23 formatting, unit, race, vet, Windows amd64/arm64 compile and native Windows test matrix.
- Obtain actionable CI logs and inspect any failures before claiming validation.
