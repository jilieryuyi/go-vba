# Public Host ByRef recovery capability

Date: 2026-12-09

## API

The public `govba.HostByRefRecoveryManager` optional interface exposes:
- `PendingHostByRefCompensations() int`
- `RetryHostByRefCompensation() error`

GoVBA-created class objects returned by `Session.NewObject` implement this capability through their public `HostObject` wrapper. Embedding applications can type-assert the capability without importing `internal/interpreter`.

For objects that do not own the interpreter's recovery queue, retry returns `ErrHostByRefRecoveryUnsupported`. The public package also aliases `HostByRefWritebackError` and `HostByRefCompensationPanicError` so callers can use `errors.As`.

The base `HostObject` interface is unchanged; this is an optional capability and does not break existing HostObject implementations.

## Tests

- `TestPublicClassObjectExposesHostByRefRecoveryManager`
- `TestPublicHostObjectReportsUnsupportedByRefRecovery`

These verify the public type assertion, empty-queue behavior, and unsupported-object sentinel.

## Validation

CI currently does not provide usable Go job steps. Formatting, tests, and vet remain unverified until a functioning Go 1.23 runner is available.
