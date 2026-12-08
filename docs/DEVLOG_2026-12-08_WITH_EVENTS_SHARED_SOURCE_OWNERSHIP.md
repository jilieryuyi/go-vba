# 2026-12-08 — Shared WithEvents source ownership

## Change

Extended `TestWithEventsBindingOwnsSourceUntilDetachment` in `internal/interpreter/with_events_ownership_test.go` to cover two independent class instances holding the same source object through typed `WithEvents` fields.

The scenario now verifies:

1. Two sinks bind to the same source.
2. The caller clears its ordinary source variable.
3. The second sink can still invoke the source and receive its event.
4. Detaching the first sink does not terminate the source.
5. The second sink can still invoke the same source after the first detaches.
6. Detaching the second (final) sink causes exactly one `Class_Terminate`.
7. Context close does not run termination again.

This is a stronger ownership invariant than a single-subscriber test: releasing one subscriber must release only its own object reference, not destroy an object still owned by another WithEvents field.

## Verification

Commit: `64c9cd68897c03dd2710594e2c9375b56f7d8157`.

No workflow run was returned for this commit at the time of recording. No gofmt, focused test, full test, race, vet, or Windows Automation pass is claimed.
