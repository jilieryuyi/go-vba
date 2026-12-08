# Development Log — Re-entrant WithEvents Self-Detachment

Date: 2026-12-08

## Change

Added `TestWithEventsHandlerCanDetachItsOwnSourceReentrantly` to `internal/interpreter/with_events_test.go`.

The regression creates a source class with a `Changed` event and a sink class with a `WithEvents` field. Its event handler stores the current value and then executes `Set source = Nothing` from inside the callback itself.

The test verifies that:

- The in-flight handler completes successfully after detaching its own source.
- The source listener is removed before the event dispatch returns.
- A subsequent event from the same still-live source does not invoke the handler.
- The source object remains independently usable by the caller.

This targets the interaction between callback leases, generation invalidation, and re-entrant subscription teardown. It complements the existing concurrent callback/disposal and source replacement tests.

## Validation

The test was committed to `main`. No local test execution is available. The workflow lookup for this commit returned no run at the time of recording; check Actions again before treating CI as complete.
