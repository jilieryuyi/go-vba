# 2026-12-08 — Event dispatch snapshot semantics

## Change

Added `TestEventDispatchUsesStableSnapshotWhenHandlersMutateSubscriptions` to `internal/interpreter/with_events_test.go`.

The regression registers two host event handlers. During the first handler's callback it removes the second handler and registers a third handler. Assertions establish the dispatch contract:

- The second handler still runs in the dispatch whose handler snapshot was already taken.
- The newly registered third handler does not run in that in-flight dispatch.
- On the next event, the removed second handler is absent and the third handler runs.
- Registration order is preserved.

This makes the behavior explicit for re-entrant event sources and host adapters: subscription mutation affects subsequent dispatches, not the current stable snapshot.

## Commits

- Test: `bf143b18b4a13d4b2c1caf5ef04b2fb6231d65fa`
- Cleanup of redundant empty setup: `d9cbe2f79e2eedeaa1163296a85b76aeb93823bc`

## Verification

No local Go toolchain execution was performed. No gofmt, focused test, full test, race, vet, or Windows native Automation pass is claimed. CI status must be checked independently after the final commit.
