# Context.Close joined event-unsubscribe diagnostics — 2026-12-11

## Change

Added `TestContextCloseJoinsEveryFailedEventUnsubscribeDiagnostic` to `internal/interpreter/context_event_callback_admission_test.go`.

The regression registers two independent event subscriptions whose first unsubscribe attempt fails. It verifies that one `Context.Close` pass attempts both callbacks, returns the aggregate `ErrHostCleanupPending`, preserves both subscription identifiers in the joined diagnostic, and leaves both obligations retryable. A second Close must complete both cleanups exactly once more and detach both callbacks.

This is a test-coverage addition; the production implementation already aggregates per-subscription failures with `errors.Join`.

## Commit

- Test: `4c5c7e7103fb16458256b1be5e8d74e4f944cd36`

## Validation

No test execution is claimed. Recent Actions runs fail before runner assignment and expose no job steps or logs. The new test must be executed on a functioning Go runner before it is treated as passing.

## Follow-up

- Run the focused event subscription lifecycle tests under `go test -race`.
- Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` once Actions provides an actual runner and step logs.
