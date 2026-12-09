# Class disposal blocks external member access

## Finding

The class disposal guard already serialized teardown and reference-lease release, but `ensureAlive` only rejected an instance after `disposed` became true. During the interval where `disposing` or `referenceDisposing` was true, external Host/runtime member access could still pass the liveness check while fields and Static environments were being released.

## Change

`classInstance.ensureAlive` now rejects access when any of these states is active:

- `disposed`
- `disposing`
- `referenceDisposing`

The existing internal-caller exception remains for `Class_Terminate`, so the lifecycle callback can still access its own instance while teardown is in progress.

## Regression coverage

- Extended `TestClassInstanceReferenceLeaseSerializesConcurrentClose` to assert that member access is rejected while owned-resource cleanup is blocked.
- Added `TestClassInstanceRejectsAccessAfterFinalReferenceIsReleased` to cover the reference-disposal window and verify that internal `Class_Terminate` access remains permitted.

## Validation

The source and tests are committed but have not been executed in this environment. GitHub Actions has been failing before runner allocation, with no test steps or runner assigned. Do not treat this change as passing until `go test ./...` and `go test -race ./...` execute successfully.
