# External dispatch panic containment

## Change

The registered Type Library dispatch boundary converts panics from a host-provided `runtime.DispatchMemberInvoker` into ordinary interpreter errors. Error-valued panic payloads preserve their identity through `errors.Is` and `errors.As`; non-error payloads remain visible in diagnostics.

All registered external invocation forms use the same guarded dispatch helper: methods, property getters, and property setters.

## Regression coverage

- Error-valued method panic preserves both `ErrExternalDispatchPanic` and the original cause.
- Non-error method panic is contained and its payload remains visible in the error text.
- Property Get panic is returned as an interpreter error.
- Property Put panic is returned as an interpreter error.

## Verification

The source and regression tests are committed to `main`. The repository Actions workflow currently reports immediate failures with `runner_id = 0` and no executed job steps; this is runner provisioning/infrastructure evidence, not a test result. A passing test result is not claimed until a Go 1.23 runner executes `gofmt`, `go test ./...`, and `go vet ./...`.
