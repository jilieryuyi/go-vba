# 2026-12-08 — Releasing an event source during its own dispatch

## Change

Added `TestEventHandlerCanReleaseItsSourceAndStopRemainingSnapshot` to `internal/interpreter/with_events_test.go`.

The first Host event callback explicitly releases the object currently raising the event. A second callback was already present in the stable dispatch snapshot.

The regression asserts that:

- The first callback can release its own source synchronously.
- Dispatch stops before invoking the second, stale snapshot entry.
- The in-flight VBA method returns without surfacing a spurious disposal error.
- Releasing the already disposed source again is idempotent.

This covers the interaction between snapshot dispatch and `eventClosed` teardown behavior.

## Commit

- `1f52bffc4ebbc9887bf374d134bdb2d0bec978d6`

## Verification

No local Go commands were run. Formatting, focused tests, full suite, race detector, vet, and Windows native Automation remain unverified until CI provides actionable results.
