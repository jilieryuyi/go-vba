# Reject late external events after Context.Close cleanup failure — 2026-12-11

## Change

Added `TestContextCloseBlocksLateEventsAfterUnsubscribeFailure` to `internal/interpreter/context_event_callback_admission_test.go`.

The test injects a first-attempt unsubscribe panic, confirms Close retains a retryable `ErrHostCleanupPending`, then fires the still-attached host callback. The callback must be rejected with `ErrEvaluationContextClosed` because external-operation admission has already been sealed. It repeats the assertion after the successful Close retry and verifies the VBA callback body was never entered.

This covers the safety boundary where an adapter cannot detach immediately: a stale host event must not execute against a context whose teardown has started.

## Commit

- `ead34cd1db6feb83a63798a83f331db79a6744b9`

## Validation

Not yet executed on a runner. The most recent Actions jobs still report failure with no step records, so no compile or test result is claimed.

## Follow-up

- Run the focused Context event callback admission and subscription state tests under `go test -race`.
- Add integration coverage proving failed event detachment blocks dependent class/environment teardown until retry succeeds.
- Restore actionable CI runner execution before treating tests as passing.
