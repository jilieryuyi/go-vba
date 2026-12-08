# Development Log — WithEvents Replacement Lifecycle

Date: 2026-12-08

## Change

Added `TestWithEventsSuccessfulReplacementDetachesOldSourceAndNothingDetachesNewSource` to `internal/interpreter/with_events_test.go`.

The test uses public VBA members to bind and detach a `WithEvents` field, and exercises the complete source-replacement path:

- Bind the first source and verify one event listener is installed.
- Replace it with a second source and verify the first source has no remaining listener while the second has exactly one.
- Fire both sources and prove only the current source reaches the sink.
- Assign `Nothing` and verify the second source is detached.
- Fire the detached source again and prove the sink state does not change.
- Verify both source variables remain callable after the sink detaches them, demonstrating that the event subscription is not the caller's object ownership.

The test deliberately uses public `Attach`/`Detach` methods rather than accessing the private `WithEvents` field from outside its class.

## Validation

The commit was pushed to `main`. No local test execution is available in this session; check the associated GitHub Actions run before claiming validation.
