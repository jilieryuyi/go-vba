# Context.Close during explicit event unsubscribe — 2026-12-11

## Change

Added `TestContextCloseRejectsWhileExplicitEventUnsubscribeIsActive` to `internal/interpreter/context_event_subscription_state_test.go`.

The test blocks a host event source's unsubscribe callback while the public unsubscribe closure is running. It verifies that `EvaluationContext.Close` returns `ErrEvaluationContextCloseReentrant`, does not advance Context teardown, and succeeds after the explicit unsubscribe drains. It also verifies that Context.Close does not invoke the already completed host unsubscribe a second time.

## Commit

- `7c0d7d5418d702703c2197b3be92b0ee1494170e`

## Validation

No local Go execution is claimed. Inspect the Actions run for this commit and verify that a runner was assigned and actual test steps ran. Earlier runs have failed at runner allocation (`runner_id=0`, empty runner name, no steps).

## Follow-up

- Execute this test with `-race` alongside `context_event_callback_admission_test.go` and `context_event_subscription_state_test.go`.
- Extend the same ordering checks to failed unsubscribe followed by Context.Close retry, and to host callback re-entry during teardown.
