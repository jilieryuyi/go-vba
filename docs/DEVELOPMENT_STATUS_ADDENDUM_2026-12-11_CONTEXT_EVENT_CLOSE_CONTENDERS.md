# EvaluationContext Close contenders during external event callbacks

Date: 2026-12-11

## Regression

Added `TestContextCloseRejectsConcurrentContendersDuringExternalEventCallback` to `internal/interpreter/context_event_callback_admission_test.go`.

The test enters a real registered external event callback and blocks its handler. It then starts 32 concurrent `EvaluationContext.Close()` calls. Every contender must receive `ErrEvaluationContextCloseReentrant`; rejected attempts must not transition the context into closing or closed state. After the event callback returns, a subsequent Close must complete, and the event handler must have run exactly once.

This extends the existing single-Close-during-callback coverage to a concurrent contender batch. It tests admission behavior; it does not claim that external event argument object references are retained beyond callback scope.

Commit:
- `5bf5831d83774da9e210b5014077c2728c026029` — add concurrent Close contender regression.

## Validation

GitHub Actions run `48701221731` (#22690) reports both Go 1.23 jobs failed immediately with `steps: null`; both job-log downloads returned `BlobNotFound` (404). No workflow step or test execution can be confirmed. No local Go execution was available in this session. No gofmt, compile, test, race, vet, or Windows pass is claimed.
