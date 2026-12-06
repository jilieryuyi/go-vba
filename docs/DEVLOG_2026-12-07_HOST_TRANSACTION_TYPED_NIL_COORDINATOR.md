# Host transaction typed-nil coordinator validation

## Changes

- Added a regression test for a typed-nil coordinator stored in the public `HostArgumentTransactionCoordinator` interface.
- Verified repeated descriptor access returns the cached `ErrInvalidHostArgumentTransaction` result rather than invoking methods on the nil receiver.
- Corrected the public validation helper documentation: Host transaction capability negotiation is already integrated into eligible interpreter Host ByRef invocations; the helper exposes the same preflight contract for adapters and conformance tests.

## Scope

- Test-only coverage for the typed-nil coordinator case.
- Documentation correction only; no runtime behavior change.

## Verification

- Not executed here. The recent GitHub Actions runs fail before test steps because hosted runners are unavailable; no test pass is claimed.
- Required: `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.

## Commits

- Regression test: `6351a3a3bf0dd110c945e6af40dee3870428e990`
- Documentation correction: `aae9a243b75e76e53af7a549a94ba0be7fefc8d5`
