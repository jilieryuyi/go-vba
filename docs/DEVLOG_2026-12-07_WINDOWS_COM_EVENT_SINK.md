# Windows COM IDispatch event sink

Date: 2026-12-07

## Implemented

Files:
- `internal/runtime/automation_event_sink_windows.go`
- `internal/runtime/automation_event_sink_windows_test.go`
- `internal/runtime/automation_connection_point_windows.go`

The native event sink exposes the seven-slot IDispatch vtable (IUnknown plus GetTypeInfoCount, GetTypeInfo, GetIDsOfNames, and Invoke). Vtable and object storage are allocated with VirtualAlloc rather than exposing a Go heap object to COM. A process-local registry maps the native interface address to the Go handler. QueryInterface supports IID_IUnknown and IID_IDispatch; AddRef/Release manage the native object's lifetime.

Invoke validates IID_NULL, captures DISPID/LCID/flags, snapshots scalar VARIANTARG values and counted BSTR payloads, and reverses rgvarg into formal argument order. The callback receives an owned Go copy and runs synchronously on the COM caller's thread. Handler errors and panics are contained and returned as E_FAIL. Unsupported interface/array/byref argument VARTYPEs are rejected with DISP_E_TYPEMISMATCH rather than exposing borrowed native pointers.

Added STA/MTA `AdviseEventSink` convenience methods to connect the sink to an existing connection point.

## Tests

- QueryInterface identity and reference-count lifetime.
- Invoke metadata and reversed scalar/BSTR argument order.
- BSTR payload copied before the native call returns.
- Unsupported object arguments rejected.
- Handler error and panic translated to HRESULT.

## Deliberate limitations

- GetTypeInfo and GetIDsOfNames return E_NOTIMPL; connection-point event sources normally invoke outgoing dispinterfaces by DISPID.
- Invoke currently snapshots scalar VARIANTs and BSTR only. VT_DISPATCH, VT_UNKNOWN, SAFEARRAY, and VT_BYREF are rejected until explicit ownership-aware inbound conversion exists.
- Event handlers execute synchronously on the COM caller's thread. The caller must keep work bounded and must not hold unrelated Go locks across COM calls. A subsequent bridge will queue/dispatch into the VBA runtime with a defined re-entrancy policy.
- EXCEPINFO population, argument-error index reporting, event-interface type information, and VBA WithEvents integration remain pending.

## Validation

No Windows/amd64 execution environment was available during this change. Run:

```sh
gofmt -w internal/runtime/automation_event_sink_windows.go internal/runtime/automation_event_sink_windows_test.go internal/runtime/automation_connection_point_windows.go
go test ./internal/runtime -run 'TestNativeAutomation(EventSink|ConnectionPoint|EventSubscription)' -count=1
go test ./...
go test -race ./internal/runtime
go vet ./...
```

## Advise lifetime pin

A race was found between obtaining the sink pointer and entering the apartment-bound Advise call: another goroutine could close the initial sink reference in that interval. Added `AddRefPointer`/`ReleasePointer` and changed both STA/MTA `AdviseEventSink` helpers to hold a temporary reference for the entire handoff and native Advise call. A regression test closes the original wrapper while the temporary pin remains and verifies Invoke still works until the pin is released.

Additional commits: temporary pin `2752b5d3`; Advise handoff integration `3e71fa20`; lifetime regression test `bfe78a5e`.

## Outgoing dispinterface IID compatibility

The first sink version only answered QueryInterface for IID_IUnknown and IID_IDispatch. Connection points for Office events query the sink for their own outgoing dispinterface IID, so that behavior would prevent a real event subscription. Added `NewNativeAutomationEventSinkForInterface`, which accepts the same custom IID supplied to `FindConnectionPoint`; the sink now answers QueryInterface for that IID as well. The connection-point wrapper retains its outgoing IID, and STA/MTA `AdviseEventSink` verifies that the sink advertises the matching IID before calling Advise. IID_NULL is explicitly rejected by QueryInterface.

Regression tests cover custom outgoing IID support, reserved-IID rejection, and IID_NULL rejection. Commits: outgoing IID implementation `31ee0f40`; tests `a725e071`; connection-point IID validation `67f60e3c`; capability query `708ee6cb`; IID_NULL correction `db7c6ce3`; IID_NULL test `e9be981e`.

## Callback-scoped scalar VT_BYREF support

The Invoke path now recognizes `VT_BYREF | VT_BOOL` and `VT_BYREF | VT_I4`. It creates a callback-scoped `DispatchReference` proxy over the borrowed caller address. Reads decode the current native scalar; writes update only the exact two-byte VARIANT_BOOL or four-byte LONG storage width. The proxy is invalidated when Invoke returns and refuses later reads/writes. Its event-reference identity is the physical caller address within the single synchronous Invoke, allowing repeated aliases to be grouped by the existing interpreter event binder.

Added `NativeAutomationEventCall.AutomationArguments`, which adapts the sink's copied values and borrowed references to the existing metadata-aware `AutomationEventArgument` contract. Callers supply typelib-derived parameter names, direction, optionality, and declared type; when direction metadata is omitted, a BYREF argument defaults to inout. This keeps VBA procedure execution and WithEvents ByRef alias/writeback semantics in the existing interpreter instead of creating a parallel runtime path.

Regression tests cover Boolean Cancel-style writeback, LONG writeback, alias identity, post-Invoke invalidation, exact caller storage width, and adaptation to the runtime event argument contract.

Current limitation: callback-scoped native ByRef proxies support only VT_BOOL* and VT_I4*. Other ByRef base types, including VT_VARIANT*, BSTR*, interface**, and SAFEARRAY**, remain explicitly rejected. Non-ByRef values are converted to VBA Variant for Empty, Null, integer, floating-point, Boolean, Error, and BSTR types; unsupported payload types fail Invoke rather than appearing as Empty.

Commits: ByRef proxy `5fc9e547`; scalar decoding and alias identity `b0c63d55`; exact-width write fix `333c3080`; runtime event argument adapter `29a9894b`; tests `bf110621` and `509d85e6`.

The borrowed-reference proxy serializes Read/Write against callback expiry with an RWMutex. Invoke teardown waits for an in-flight scalar access to finish; accesses beginning after teardown fail without dereferencing the caller's expired address. This protects the Go wrapper lifecycle boundary, but callers must still keep event work synchronous and must not intentionally retain the borrowed reference beyond Invoke.
