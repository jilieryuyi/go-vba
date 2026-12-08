# 2026-12-08 — Event dispatch during Class_Terminate

## Change

Added `TestClassTerminateCanDispatchAnotherObjectsEvent` to `internal/interpreter/with_events_test.go`.

The test creates an event source and a separate owner object. The owner's `Class_Terminate` calls a public method on the source, which raises an event. A Go host subscriber observes the event.

The assertions cover:

- The unrelated object's event is delivered synchronously while another instance is terminating.
- The callback receives the expected argument.
- The shared EvaluationContext frame is restored after the lifecycle callback.
- The source remains usable and can dispatch another event after the owner has been released.

This tests reentrant cross-object work during teardown without conflating it with the terminating object's own WithEvents subscriptions.

## Commits

- Regression test: `aaedbd840edea7b8888169b58257813169ff35b9`
- Explicit call syntax correction: `bf2fdd8eec1974e5d3b18bfe0e0ed857403d18a4`

## Verification

No local Go test command was executed. No gofmt, focused test, full test, race, vet, or Windows native Automation pass is claimed. CI must be checked for the final code commit.
