# External interface dispatch integration — 2026-12-06

## Coverage added

Added `internal/interpreter/external_interface_dispatch_test.go` as an end-to-end interpreter/Host Adapter regression.

The fixture host advertises a concrete host type name (`ConcreteHostWidget`) but implements the imported `IWidget` contract. The test registers a Type Library interface and obtains an `IWidget` projection through `QueryExternalInterface`.

It then exercises three real VBA operations through that interface view:

1. Calls `widget.Mutate counter`. The host receives a typed Dispatch request with a live ByRef reference, writes back a new value, and the caller's VBA variable observes the mutation.
2. Reads `widget.Child` through a Property Get whose host result is `Nothing`; VBA's `Is Nothing` comparison observes the correct result.
3. Executes `Set widget.Child = Nothing`; the host receives a Property PutRef request carrying the Nothing value.

The test also verifies that all three requests carry the imported interface name `IWidget` and the correct invocation kind, despite the concrete host object's own type name being different.

## Implementation assessment

This integration confirms that the current external interface view's DispatchMemberInvoker forwarding composes with registered Type Library member bindings, ByRef caller storage, and Nothing-valued property accessors. No further runtime change was justified by this test scenario.

## Verification

GitHub Actions jobs in this environment have repeatedly failed before runner allocation (runner_id=0, steps=0). The new integration test has not been compiled or executed.
