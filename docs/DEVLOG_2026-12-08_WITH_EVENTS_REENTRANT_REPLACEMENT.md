# 2026-12-08 — Re-entrant WithEvents source replacement

## Change

Added `TestWithEventsHandlerCanReplaceItsSourceDuringDispatch` to `internal/interpreter/with_events_test.go`.

The sink's event handler replaces its own WithEvents source while an event from the old source is being dispatched. The regression checks:

- The in-flight callback completes and writes its result.
- The old source has no remaining listener after replacement.
- The replacement source has exactly one active listener.
- Later events from the old source no longer reach the sink.
- Events from the replacement source reach the sink.

This specifically exercises the callback → VBA procedure → WithEvents assignment → unsubscribe/subscribe path re-entrantly, rather than only testing replacement from an external caller.

## Verification

Test commit: `03dde6e525cbab0b50c798eeecfbb88c4c869a73`.

The previous commit's workflow (`47963381392`) reported failed Linux and Windows jobs with null step lists and no job logs. The latest test commit had no workflow run returned at lookup time. No source/test pass is claimed. gofmt, focused tests, full tests, race, vet, and Windows native Automation remain unverified.
