# 2026-12-08 — Host event panic boundary

## Change

Added `TestHostEventSubscriptionContainsPanicAndUnsubscribeIsIdempotent` to `internal/interpreter/with_events_test.go`.

The test registers a Go host callback through `EvaluationContext.SubscribeEvent`, deliberately panics inside that callback, and dispatches the event through a VBA class source. It checks that:

- The panic is contained at the host callback boundary.
- The resulting error retains both the callback-boundary context and panic message.
- Calling the returned unsubscribe function twice is safe.
- A subsequent event dispatch succeeds after unsubscription.

This is a regression for the public host subscription API, distinct from VBA `WithEvents` procedure dispatch.

## Verification

Test commit: `b585c04f176cdf7744ce907d82e46cc07b4463ce`.

No workflow run was returned for this commit at lookup time. No gofmt, focused test, full test, race, vet, or Windows native Automation pass is claimed.
