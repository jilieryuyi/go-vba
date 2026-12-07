# Windows STA Automation executor

Date: 2026-12-07

## Implementation

Added a Windows/amd64 `NativeAutomationSTA` with:

- A dedicated goroutine locked to one OS thread.
- `CoInitializeEx(COINIT_APARTMENTTHREADED)` and matching same-thread `CoUninitialize`.
- Explicit creation of the thread message queue before the constructor reports readiness.
- A real Win32 message pump using `MsgWaitForMultipleObjectsEx`, `PeekMessageW`, `TranslateMessage`, and `DispatchMessageW`.
- Synchronous callback dispatch, inline same-thread reentrancy, panic isolation, accepted-task draining, and rejection of new work after shutdown begins.
- A bounded message-pump wait so shutdown can observe its closed state even if the best-effort wake message cannot be posted.
- `WithResourceScope` and `WithDispatchReference` helpers so reference acquisition, callback use, and cleanup can be kept inside one STA callback.

The implementation intentionally does not call `CoWaitForMultipleHandles` or pump COM calls on arbitrary caller threads. All native interface operations should be routed through the owning apartment or explicitly marshaled.

## Tests added

- Stable OS thread identity and inline reentrancy.
- Resource-scope cleanup on the STA thread.
- Draining accepted work and rejecting work after Close.
- Panic containment while keeping the executor alive.
- Dispatch reference acquisition/use/Release thread affinity and exactly-once cleanup.

## Important limitations

This is the STA execution and message-pump foundation, not yet a cross-apartment transport. A pointer obtained in an STA must not be passed directly to an MTA or another STA. The next implementation step is a one-shot COM marshaling lease based on `CoMarshalInterThreadInterfaceInStream` / `CoGetInterfaceAndReleaseStream`, with explicit stream ownership, single-consumption semantics, and tests for failure cleanup. Connection-point event sinks must later bind Advise/Unadvise to their owning STA and keep callbacks on a COM-permitted execution path.

## Validation

No local Windows/amd64 Go commands were run in this environment. The Windows-specific source and tests are committed but unverified. Required checks on a Windows runner:

```sh
gofmt -w internal/runtime/automation_apartment_sta_windows.go internal/runtime/automation_apartment_sta_windows_test.go
go test ./internal/runtime -run '^TestNativeAutomationSTA' -count=1
go test ./...
go test -race ./internal/runtime
```
