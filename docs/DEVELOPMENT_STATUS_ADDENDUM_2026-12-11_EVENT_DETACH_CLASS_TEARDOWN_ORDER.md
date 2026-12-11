# Gate class teardown on successful Context event detachment — 2026-12-11

## Regression added

Added `TestContextCloseDefersClassTerminationUntilEventDetachRetry` in `internal/interpreter/context_event_callback_admission_test.go`.

The test creates a real class instance with a `Class_Terminate` marker and registers a Context-owned external event source whose first unsubscribe attempt panics. It verifies:

- The first `EvaluationContext.Close` returns `ErrHostCleanupPending`.
- `Class_Terminate` is not called while the event source may still retain a callback.
- The class instance remains registered, undisposed, and retains its field Environment.
- A later successful Close retry detaches the event source before terminating and disposing the class exactly once.
- A further Close remains idempotent.

This is an ordering regression: Context-owned event detachment is a prerequisite for dismantling the class/object graph.

## Commits

- `bb1aa4b4b2a52215dfb102bdff6e6fceda0bf5e5`: integration regression.
- `bfa1a93235066a09e7d8fb1e5d8ef0feeaf5b086`: correct pre-retry disposal assertion.
- `848f441fad8d60168660d833c9b1c9d0f9c0fa62`: import formatting follow-up.

## Validation

Not yet executed. Latest Actions jobs still terminate without runner step records. No Go compile, unit-test, race, or Windows result is claimed.

## Next

- Check this test's first run for actual runner assignment and step logs.
- Run focused event callback admission, Context Close, and WithEvents disposal suites under `-race`.
- Extend ordering coverage to multiple event sources and class-owned WithEvents subscriptions.
