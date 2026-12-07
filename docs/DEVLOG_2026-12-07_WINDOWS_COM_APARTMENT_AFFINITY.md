# Windows COM reference apartment-affinity contract

Date: 2026-12-07

## Distinguish wrapper lifetime from COM threading

The native dispatch, unknown, and arbitrary-interface wrappers use mutexes and active-call pins to prevent their owned interface pointer from being released while a wrapper operation is in progress. These mechanisms protect Go-side wrapper lifetime only.

They do not:
- initialize or balance COM apartment state;
- marshal an interface pointer between apartments or OS threads;
- make an apartment-threaded COM object agile;
- guarantee that a resource scope is closed on the apartment that owns its references.

Consequently, callers must perform QueryInterface, Invoke, AddRef, and Release in a COM-permitted apartment context. A scope containing apartment-bound references must be closed on a thread permitted to release those references. Cross-apartment use must go through COM marshaling (or a host-provided apartment dispatcher), not by sharing the Go wrapper or copying Pointer().

## Changes

- Expanded the contract on `NativeAutomationDispatchReference`, including Invoke, Pointer, and Close.
- Documented the same limitation for `NativeAutomationInterfaceReference` and `NativeAutomationUnknownReference`.
- No automatic thread pinning or apartment dispatcher was added: the repository does not yet have an owning event-sink/adapter abstraction that can safely initialize, marshal, dispatch, and uninitialize COM on behalf of callers.

## Verification

No local Go commands were executed. Recommended Windows validation:

```sh
gofmt -w internal/runtime/automation_dispatch_reference_windows.go internal/runtime/automation_interface_reference_windows.go internal/runtime/automation_unknown_reference_windows.go
go test ./internal/runtime
go test -race ./internal/runtime
go test ./...
```

Run these on Windows/amd64 with the project's native Automation test prerequisites. A Linux test run cannot validate COM apartment behavior.
