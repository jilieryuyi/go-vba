# Development log — WithEvents callback panic(nil) containment

Date: 2026-12-10

## Changes

Continued the WithEvents callback and replacement lifecycle audit.

In `internal/interpreter/events.go`:

- `invokeHostEventCallback` now uses an independent completion flag. Host event callback panic(nil) is converted into an error rather than escaping the external callback boundary.
- `invokeEventHandler` uses the same pattern for VBA class event handlers, so panic(nil) is returned through the normal RaiseEvent error path.
- The previous WithEvents source hold release now uses a completion flag. If `runtime.CloseOwnedObjectReferences` panics(nil), the temporary hold is retained in `storage.pendingObjectCleanup` instead of being mistaken for a successful release.

## Regression coverage

Added `internal/interpreter/with_events_panic_nil_test.go`:

- `TestInvokeHostEventCallbackContainsPanicNil`
- `TestInvokeEventHandlerContainsPanicNil`
- `TestEventCallbackHelpersPreserveReturnedErrors`

The tests cover both panic boundaries and confirm ordinary returned errors preserve their identity.

## Commits

- `4df3b323` — contain nil panics in event callbacks.
- `d58e5c07` — add event callback panic(nil) tests.
- `e5b4edea` — retain previous event source after panic(nil) during release.

## Validation

No local Go test, race, vet, or gofmt run is claimed. CI status must be checked independently; prior workflow log retrieval encountered a missing log artifact and did not establish a source-level test failure.

## Next

- Add an integration regression for a previous WithEvents source whose owned-reference release panics(nil), proving the temporary hold remains in the variable cleanup queue.
- Continue the Context.Close dependency and re-entrant event teardown audit.
- Check all remaining `recover() != nil` sites in interpreter callback boundaries, not just events.go.
