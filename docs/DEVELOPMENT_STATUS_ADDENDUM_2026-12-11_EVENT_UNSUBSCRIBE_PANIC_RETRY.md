# Event unsubscribe cleanup-panic retry regression — 2026-12-11

Added `TestNativeAutomationEventUnsubscribePanicRemainsRetryable` for the unsubscribe state machine.

The test injects a panic on the first cleanup attempt, verifies that the panic is propagated to the caller, retries cleanup successfully, then calls unsubscribe again to verify successful-close idempotence. It asserts exactly two cleanup attempts.

This specifically exercises the deferred state reset in `newNativeAutomationEventUnsubscribe`: a cleanup panic must not leave `closing=true` permanently and must not falsely mark the subscription closed.

## Commit

- `bbd0f64eb77a9fcd4ef89bb310a154a254bb6dc3`

## Validation

Not executed. The most recent retry of Actions run #22844 (`48712228568`) again reported both Linux and Windows jobs as failed with null step summaries. Fetching job logs returned BlobNotFound; no test output or runner diagnostics were available. Do not treat this regression as passing.

## Next

- Restore actionable CI execution and inspect actual runner logs.
- Run focused Windows tests for unsubscribe reentry, concurrent close, error retry, and panic retry.
- Add an end-to-end test through `SubscribeAutomationEvent` with an in-flight native Invoke and callback-initiated unsubscribe.
