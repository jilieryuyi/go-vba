# Host transaction snapshot isolation under an external write

## Coverage gap

The transaction model already had stale-commit tests, but the race-safe concurrent conformance fixture did not explicitly prove repeatable reads after a competing Host writer publishes between Begin and Read. That is a distinct isolation guarantee from simply rejecting a stale Commit.

## Regression

Added `TestHostTransactionSnapshotRemainsStableAcrossExternalWrite`:

1. Begin a transaction while a location contains value 7 at version 1.
2. Publish a competing Host write of value 99 and advance the version.
3. Read the location twice through the original transaction; both reads must still return the Begin snapshot (7).
4. Stage a local value and attempt Commit.
5. Require `errors.Is(err, runtime.ErrHostArgumentTransactionConflict)`.
6. Verify the competing value 99 remains intact, the version remains 2, no successful Commit was counted, and Close executes once.

The fixture protects shared Host state with a mutex. Transaction-local snapshot/staging state remains confined to the test goroutine.

## Scope

Regression test only. No production runtime behavior or public API changed. This test complements existing overlapping-transaction atomicity tests; it does not replace them.

## Verification

Not executed locally. GitHub Actions must reach actual test steps before any pass is claimed. Required checks remain `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.

## Commit

- `9c4cfd3f8ff76d0ddb1b0b9d804ba25385e1ac62`
