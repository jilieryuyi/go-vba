# Development handoff — WithEvents Subscribe/disposal pin regression

Date: 2026-12-09

## Implementation

Added `internal/interpreter/with_events_subscribe_disposal_integration_test.go`.

The regression deliberately calls the production `classInstance.bindWithEvents` path directly, rather than invoking a VBA member procedure. This isolates the WithEvents reservation/commit pin from the independent active-invocation guard.

Test sequence:

1. Construct a real class instance with a declared `WithEvents` field and matching event handler.
2. Start binding against a Host `EventSource` whose `SubscribeEvent` callback blocks on a channel.
3. While Host Subscribe is blocked, call `EvaluationContext.ReleaseObject`.
4. Require `ErrClassInstanceDisposalInProgress`; disposal must not consume `Class_Terminate`, close the field Environment, or invalidate the in-flight candidate.
5. Resume Subscribe and require the binding to finish successfully.
6. Retry ReleaseObject and assert exactly one subscription and exactly one unsubscribe.
7. Close the EvaluationContext.

This specifically checks that the per-field binding reservation increments the instance pin before entering adapter code, and that the pin remains held until binding publication/cleanup has completed.

## Validation status

- Test source committed in `c533ed64`, then corrected in `6ede3807` to bypass the active VBA invocation guard and isolate the WithEvents commit pin.
- No local Go toolchain execution is claimed.
- GitHub returned no push workflow run for commit `6ede3807718c8b5979899760b52f73adb6523050` at the time of inspection. This is not a test pass.
- Run focused test, `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows Automation when a usable Go 1.23 runner is available.

## Next implementation target

Add the concurrent counterpart: hold Host Subscribe open, request disposal from a separate goroutine, and verify the caller receives the retryable disposal-in-progress error without blocking behind adapter code. Then release Subscribe and retry disposal. Include a second WithEvents field to prove the reservation is per-field while the instance lifetime pin is shared.

Do not change production locking unless this test reveals a concrete failure. Adapter Subscribe/Unsubscribe callbacks must remain outside `withEventsMu` and `eventMu`.

## Architecture

GoVBA remains a standalone VBA language runtime/interpreter. Office object-model integration remains behind Host Adapters and will later connect to the user's existing Go Office kernel.
