# Windows COM connection-point subscription lifecycle

Date: 2026-12-07

## Scope

This continuation adds the native connection-point plumbing required before a Go-backed COM event sink can be advised. It does not yet implement the COM-callable IDispatch sink or translate event DISPIDs/VARIANT arguments into VBA procedure calls.

## Implemented

File: `internal/runtime/automation_connection_point_windows.go`

- Added the standard `IID_IConnectionPointContainer` and `IID_IConnectionPoint` identifiers.
- Added STA/MTA `FindConnectionPoint` methods. They query `IConnectionPointContainer`, call vtable slot 4 (`FindConnectionPoint`), and return an owned `IConnectionPoint` wrapper.
- Added `NativeAutomationConnectionPoint.Advise`, using vtable slot 5, and `NativeAutomationEventSubscription.Unadvise`, using slot 6.
- Added STA/MTA apartment-bound Advise, Unadvise, and connection-point Close entry points.
- A successful Advise owns a cookie until Unadvise succeeds. Failed Unadvise retains the cookie and active-subscription count for retry. Connection-point Close refuses to release the interface while a subscription or Advise operation is outstanding.
- If Advise reports failure but unexpectedly returns a nonzero cookie, `NativeAutomationAdviseError` retains a cleanup subscription and exposes `RetryCleanup`.
- Connection-point lookup rollback retains failed Release obligations through `NativeAutomationReferenceCleanupError`.

## Marshaling lease cleanup correction

An unconsumed `CoMarshalInterThreadInterfaceInStream` stream requires `CoReleaseMarshalData` before `IStream::Release`. The marshaled lease now performs both operations on the source apartment. It records successful marshal-data revocation separately, so a failed stream Release can be retried without revoking marshal data twice. A failed `CoReleaseMarshalData` keeps the stream available for a full retry.

## Tests

- STA lookup, Advise, Unadvise, and release thread-affinity checks.
- Active subscription blocks connection-point Close.
- Failed Unadvise retains cookie and can be retried.
- Failed Advise with a nonzero cookie retains the cleanup obligation.
- Marshal-data release failure and stream Release failure are retryable and idempotent.

## Validation status

No local Windows/amd64 test execution was available. CI must pass before these Windows-only paths are considered verified. Run:

```sh
gofmt -w internal/runtime/automation_connection_point_windows.go internal/runtime/automation_connection_point_windows_test.go internal/runtime/automation_marshaled_interface_windows.go internal/runtime/automation_marshaled_interface_windows_test.go
go test ./internal/runtime -run 'TestNativeAutomation(ConnectionPoint|EventSubscription|MarshaledInterface)' -count=1
go test ./...
go test -race ./internal/runtime
go vet ./...
```

## Remaining work

1. Implement a COM-callable event sink exposing IUnknown/IDispatch with QueryInterface/AddRef/Release/GetTypeInfoCount/GetTypeInfo/GetIDsOfNames/Invoke.
2. Define a safe event payload model and convert borrowed native VARIANT arguments before returning from Invoke.
3. Bind event sink callback execution to the source STA and bridge to the VBA runtime without holding Go wrapper locks across user code.
4. Integrate `WithEvents` variable lifetime, event error handling, and automatic Unadvise during object teardown.

## Re-entrancy and panic hardening

- Advise now reserves the connection point before entering COM, preventing a concurrent Close from releasing it mid-call. The reservation is rolled back on errors or panic and transferred to the subscription on success.
- Unadvise resets its in-progress guard after panic so a later cleanup attempt remains possible.
- FindConnectionPoint converts a callback panic into an error and still releases the queried container. A regression test verifies that cleanup path.
- Additional commits: Advise reservation rollback `2dfa0183`; Unadvise panic reset `ab2cf53c`; FindConnectionPoint panic cleanup `523340da`; regression test `ac11c1e9`.
