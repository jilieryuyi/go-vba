# External dispatch panic containment

## Change

The registered Type Library dispatch boundary now converts panics from a host-provided `runtime.DispatchMemberInvoker` into ordinary interpreter errors. Error-valued panic payloads are wrapped with `%w`, preserving `errors.Is` and `errors.As`; non-error payloads remain in the diagnostic.

## Regression coverage

- Error-valued host panic preserves both `ErrExternalDispatchPanic` and the original cause.
- Non-error host panic is contained and its payload remains visible in the error text.

## Verification

The source and regression tests were committed to `main`. A passing test result is not claimed until a Go 1.23 runner executes `gofmt`, `go test ./...`, and `go vet ./...`.
