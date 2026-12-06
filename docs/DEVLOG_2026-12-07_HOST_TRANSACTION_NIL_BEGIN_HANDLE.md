# Host transaction Begin nil-handle conformance

## Scope

Harden the public Host transaction adapter's Begin boundary with regression coverage for malformed nil results.

## Changes

- Added coverage for a coordinator returning a nil transaction with no error. The adapter must reject the result with `ErrInvalidHostArgumentTransaction`.
- Added coverage for a coordinator returning a nil transaction together with its own error. The original Begin error must remain discoverable with `errors.Is`; no transaction handle may be fabricated.
- Added a typed-nil transaction case. A nil pointer stored in the `HostArgumentTransaction` interface must be treated as nil, not wrapped as a usable transaction.
- The tests exercise the existing adapter guard in `publicHostArgumentTransactionCoordinatorAdapter.Begin`; no production behavior was changed.

## Verification

- Not executed in this environment. GitHub Actions has recently failed before job steps because runners were not allocated; this change is not reported as passing.
- Required follow-up: run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on an allocated Linux runner, plus the Windows native Automation job.

## Commits

- Regression tests: `083566f857d64c02bb2a949673db86fd8f0a496b`
- Fixture cleanup: `186e07511fafe0c7e1ad2035453a5f594e6afd55`
