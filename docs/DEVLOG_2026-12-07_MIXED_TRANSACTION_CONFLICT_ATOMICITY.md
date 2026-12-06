# Mixed scalar and array transaction conflict atomicity

## Regression coverage

Added `TestHostProcedureMixedScalarArrayConflictPublishesNeitherStagedWrite` on the real public Host Procedure invocation path.

The VBA procedure mutates both a scalar ByRef argument and a dynamic array ByRef argument in one transaction. The test runs two conflict variants:

1. The scalar location's version changes after both values have been staged. Commit must reject the transaction; the competing scalar value remains, and the array retains its original bounds and elements.
2. The array location's version changes after staging. Commit must reject the transaction; the competing array value and metadata remain, and the scalar retains its original value rather than receiving the staged increment.

Both variants assert one Begin, one Commit attempt, no Rollback after Commit has been attempted, and one Close. These assertions ensure a conflict at either member prevents publication of every staged write in the mixed transaction.

## Scope

This is interpreter invocation-path coverage using the existing atomic coordinator test double. It does not implement a production Host adapter. The production adapter contract remains responsible for validating every declared location before publishing any scalar or array update, and for publishing array value plus declaration metadata together.

No production implementation or public API changed.

## Verification

Not executed locally. GitHub Actions has previously failed before runner steps were entered; do not interpret that as a Go test result. Required validation remains gofmt, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.

## Commit

- `5733931fefa145db329955ae44d165804a92e9a6`
