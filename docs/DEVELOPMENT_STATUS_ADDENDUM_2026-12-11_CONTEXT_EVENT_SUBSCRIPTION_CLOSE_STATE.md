# Context event subscription close-state regressions — 2026-12-11

## Scope

Added focused interpreter-level tests for the `contextEventSubscription` close state machine. These tests complement the existing public Context event tests by asserting the internal transition invariants directly.

## Regressions

- `TestContextEventSubscriptionCloseRejectsConcurrentAttemptWithoutLosingRetry`: holds the first external unsubscribe in flight, verifies a concurrent close returns `errContextEventUnsubscribeInProgress`, then verifies the successful first close leaves the subscription closed and the external callback ran exactly once.
- `TestContextEventSubscriptionCloseRestoresRetryAfterPanic`: injects a panic on the first external unsubscribe, verifies panic containment resets `closing` without setting `closed`, then verifies a retry succeeds and subsequent close remains idempotent.

## Commit

- Test file: `internal/interpreter/context_event_subscription_state_test.go`
- Commit: `5206706fa910e2b9966a661d040fe88eb6dd5d1b`

## Validation

Actions run #23205 (`48746842659`) was queued when this record was written. No test result is claimed. Check whether a runner is assigned and inspect actual steps/logs; prior runs repeatedly failed before runner allocation.

## Next

- Run the focused tests under the race detector together with the existing Context event callback admission and unsubscribe retry suites.
- Continue from the event subscription ownership boundary into end-to-end external event dispatch, unsubscribe, and Context.Close ordering.
