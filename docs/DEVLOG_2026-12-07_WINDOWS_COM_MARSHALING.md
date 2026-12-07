# Windows COM one-shot interface marshaling

Date: 2026-12-07

## Implementation

Added `NativeAutomationMarshaledInterface`, a one-shot transport lease around the `IStream` returned by `CoMarshalInterThreadInterfaceInStream`.

Both `NativeAutomationSTA` and `NativeAutomationMTA` now expose:

- `MarshalDispatchReference`: executes on the source apartment, obtains a temporary AddRef'd IDispatch pointer, calls the COM marshaler, and releases the temporary reference before returning.
- `UnmarshalDispatchReference`: executes on the destination apartment, consumes the stream with `CoGetInterfaceAndReleaseStream`, and adopts the returned IDispatch reference.
- `CloseMarshaledInterface`: releases an abandoned, unconsumed stream from the source apartment.

The lease has synchronized one-shot state. It marks the stream consumed before entering `CoGetInterfaceAndReleaseStream`; COM owns stream release during that call, including an HRESULT failure. A second consume is rejected. An abandoned lease can be closed exactly once. If marshal succeeds but temporary AddRef cleanup fails, the newly-created stream is also released rather than being lost.

The transport token contains only the stream pointer and lifecycle state. The unmarshaled interface wrapper is created inside the destination callback and must continue to be used and released through that destination apartment. This API does not make a wrapper apartment-neutral.

## Regression coverage

Added Windows/amd64 tests for:
- STA-to-MTA marshaling and unmarshal thread affinity.
- Temporary source AddRef cleanup.
- Stream release by `CoGetInterfaceAndReleaseStream`.
- Exactly-once lease consumption and duplicate-consume rejection.
- Unmarshal HRESULT failure while preserving consumed state.
- Idempotent close of an abandoned stream.

The native calls are replaceable in tests so ownership and thread-affinity behavior can be exercised without starting an external Office process.

## Validation and limitations

No local Windows/amd64 Go commands were run. The source and tests are committed but remain unverified until a Windows runner succeeds. Required checks:

```sh
gofmt -w internal/runtime/automation_marshaled_interface_windows.go internal/runtime/automation_marshaled_interface_windows_test.go
go test ./internal/runtime -run '^TestNativeAutomationMarshaledInterface' -count=1
go test ./...
go test -race ./internal/runtime
go vet ./...
```

This is the first dispatch-interface transport path. General IID marshaling, event connection-point ownership, cancellation/timeouts, and end-to-end Office activation remain future work.

## Follow-up: arbitrary IID transport

The lease now stores the requested `NativeAutomationInterfaceID`, rather than assuming `IID_IDispatch`. Added `MarshalInterfaceReference` and `UnmarshalInterfaceReference` on both STA and MTA executors. Generic unmarshal adopts a `NativeAutomationInterfaceReference` preserving the IID. Dispatch-specific unmarshal rejects a lease carrying a different IID before consuming it.

A regression test exercises a custom IID through MTA-to-STA transport and verifies that the exact IID reaches both COM marshaling calls and remains attached to the returned wrapper.

Additional commits: generic IID retention `01568290`; arbitrary IID transport `b24188f4`; dispatch IID guard `84fe3eb2`; custom IID round-trip test `c522d6d3`.

## Cleanup hardening

Failed cleanup of either the temporary source AddRef or an abandoned marshaling stream is routed through `cleanupNativeAutomationReferenceAfterFailure`. If Release still fails on its retry attempt, the returned `NativeAutomationReferenceCleanupError` retains an `AutomationResourceScope` so the exact pointer Release can be retried without repeating the marshal/unmarshal operation. Dispatch unmarshal also rejects a custom-IID lease before consuming it; a regression test confirms the caller can still close that lease on the source apartment.

Additional commits: failed cleanup retention `54aec76b`; IID mismatch regression `4823dee7`.

## Follow-up: release abandoned marshal data

An unconsumed stream must not be disposed by calling only `IStream::Release`. The lease now calls `CoReleaseMarshalData` in the source apartment first, then releases the stream. The lease records successful marshal-data revocation separately from stream Release, so a failed Release can be retried without calling `CoReleaseMarshalData` twice. A failed `CoReleaseMarshalData` retains the stream unchanged. Added retry/idempotency tests for both failure points.

Additional commits: `CoReleaseMarshalData` lifecycle fix `dca1bb14`; lifecycle tests `6d39f3bc`; source-apartment cleanup test fix `cb1e5b03`.

