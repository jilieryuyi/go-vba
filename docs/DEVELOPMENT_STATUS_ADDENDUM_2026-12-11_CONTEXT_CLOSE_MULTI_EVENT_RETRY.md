# Context.Close retries only failed event subscriptions — 2026-12-11

## Change

Added `TestContextCloseRetriesOnlyFailedEventSubscriptions` to `internal/interpreter/context_event_callback_admission_test.go`.

The test registers two independent event subscriptions in one EvaluationContext. One host unsubscribe panics on its first attempt while the other succeeds. It verifies that the first Close reports pending cleanup, the successful subscription is removed immediately, and the retry invokes only the failed unsubscribe. The test checks both callback attachment and exact unsubscribe call counts before and after retry, without depending on map iteration order.

## Commit

- `5c85d6e2796b48ec56ab045e30e9922243bb3962`

## Validation

No local Go test execution is claimed. Check the Actions run for this commit for an assigned runner and actual test steps. A completed workflow with `runner_id=0` and no steps is infrastructure failure, not a test result.

## Follow-up

- Execute `go test -race ./internal/interpreter -run 'TestContextCloseRetriesOnlyFailedEventSubscriptions|TestContextCloseRetriesFailedEventUnsubscription|TestContextCloseRejectsWhileExplicitEventUnsubscribeIsActive'`.
- Review aggregate cleanup error reporting when several subscriptions fail in the same Close pass.
