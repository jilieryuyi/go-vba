# Host ByRef panic cause preservation

Date: 2026-12-09

## Review finding

The recovery lease wrappers now preserve error-valued panic payloads, but the outer Host ByRef compensation panic type still lacked an `Unwrap` method. A Host `ArgumentReference.Write` callback that used `panic(err)` was safely captured, yet callers could not inspect the original cause with `errors.Is` or `errors.As`.

## Change

- Added `Unwrap() error` to `HostByRefCompensationPanicError`.
- Error-valued panic payloads now remain discoverable through the complete compensation error chain.
- Added `TestByRefRecoveryWritePanicPreservesErrorCause`, covering error identity, argument index, durable failed task state, and successful retry without losing the original cause.

## Commits

- Runtime fix: `3de62a7cc98be2615fc324a134193e237ff51016`
- Regression test: `6fcc56e9ba669264387fb49e481316e73f6ece3c`

## Validation

Go commands were not executed in this session. gofmt, focused tests, race tests, full tests, and vet remain pending.
