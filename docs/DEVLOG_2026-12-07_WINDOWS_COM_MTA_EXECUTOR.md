# Windows COM MTA executor

Date: 2026-12-07

## Purpose

`NativeAutomationMTA` provides a narrow, Windows/amd64-only execution boundary: it starts one goroutine, locks it to one OS thread, initializes COM with `COINIT_MULTITHREADED`, serializes submitted callbacks, drains queued work during shutdown, and calls `CoUninitialize` on that same thread.

Callers should create/acquire MTA-owned COM references inside `Do`, use them only in callbacks dispatched by that executor, and close them there. A pointer obtained in an STA is not made valid in this MTA by passing it to `Do`; transfer between apartments still requires COM marshaling.

## Lifecycle guarantees

- Constructor returns only after COM initialization succeeds.
- Each callback executes on the same locked OS thread.
- Reentrant `Do` from that thread executes inline to avoid self-deadlock.
- Callback panics are converted to errors; the worker continues processing later tasks.
- `Close` rejects new work, drains already queued callbacks, and uninitializes COM on the worker thread.
- `WithResourceScope` creates an `AutomationResourceScope` inside the callback and closes it before returning, so registered COM cleanup runs on the apartment thread; callback and cleanup errors are joined, including a recovered callback panic.
- `Close` from the worker is rejected to avoid self-join deadlock.

## Scope and limitations

This is an MTA executor, not an STA message pump, event sink, or marshaling layer. It does not accept arbitrary external interface pointers safely, and it does not automatically bind `AutomationResourceScope` cleanup to the executor. Those integrations must preserve ownership and ensure every apartment-bound Release runs on a permitted apartment.

## Tests

Added Windows tests for stable thread identity/reentrancy, queued-task draining and post-close rejection, panic isolation, same-thread resource-scope cleanup, actual wrapper Release thread affinity, and combined callback/cleanup errors, including panic during a scoped callback. No local Windows build or test command was run in this environment.

Recommended validation on Windows/amd64:

```sh
gofmt -w internal/runtime/automation_apartment_mta_windows.go internal/runtime/automation_apartment_mta_windows_test.go
go test ./internal/runtime -run '^TestNativeAutomationMTA' -count=1
go test -race ./internal/runtime
go test ./...
```