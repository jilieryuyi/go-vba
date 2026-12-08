# Intermediate Host Property Set handler ownership

Date: 2026-12-09

Added `internal/interpreter/host_member_intermediate_property_set_handler_test.go`.

The test forwards an Object ByRef parameter through an intermediate VBA procedure into an external Property Set (PropertyPutRef). The Host callback writes Nothing through the live reference and then returns a mapped Automation error.

The intermediate procedure owns an `On Error GoTo` handler. It captures Err.Number, Description and Source, executes `Resume Next`, completes the next statement and returns to its caller.

Assertions cover:
- Intermediate handler ownership rather than outer-handler ownership.
- The completed object-reference mutation remains visible at the original caller.
- Resume Next continues after the failing Property Set statement.
- The caller's error policy does not steal an error already handled by the callee.
- PropertyPutRef is dispatched exactly once and handler state is cleared.

Commit: `ca3eb259e0374ed6fa36460a8f582bb63e5a847c`.

CI execution is pending; no passing test is claimed.
