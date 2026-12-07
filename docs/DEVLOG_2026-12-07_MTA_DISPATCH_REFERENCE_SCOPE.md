# MTA-scoped IDispatch reference ownership

Date: 2026-12-07

## Change

Added `NativeAutomationMTA.WithDispatchReference` as a narrow ownership helper for native dispatch references.

The helper accepts an acquisition callback that runs on the executor's locked MTA thread and returns a `NativeAutomationDispatchReference` owning exactly one COM reference. The reference is registered with an `AutomationResourceScope` before the user callback runs. Scope teardown releases the reference on the same MTA thread, including when the callback returns an error or panics.

The helper deliberately accepts an acquisition callback rather than a raw `uintptr`. This makes the apartment boundary explicit: acquisition, use, and release all happen inside the executor callback. It does not marshal a pointer received from an STA or make a non-agile COM object safe to use across apartments; callers must still use COM marshaling when crossing apartment boundaries.

If acquisition returns both a reference and an error, the helper attempts to close that reference on the MTA thread and joins any cleanup error with the acquisition error. A nil reference without an error is rejected.

## Regression coverage

- Acquisition, callback use, and final Release execute on the executor's same OS thread.
- The owned reference is released exactly once after a successful callback.
- A callback error is preserved and does not skip reference cleanup.

## Validation

No local Windows/amd64 Go commands were run in this environment. The new native tests are committed but remain unverified until a Windows runner executes them. Required checks:

```sh
gofmt -w internal/runtime/automation_apartment_mta_windows.go internal/runtime/automation_apartment_mta_windows_test.go
go test ./internal/runtime -run '^TestNativeAutomationMTAWithDispatchReference' -count=1
go test ./...
go test -race ./internal/runtime
```
