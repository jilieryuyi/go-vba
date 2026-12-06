# Host transaction multi-location snapshot and read-skew prevention

## Regression scenario

Added `TestHostTransactionSnapshotPreventsReadSkewAcrossLocations` to the synchronized coordinator conformance fixture.

- Initial committed state is `(A1=1, B1=1)` with both versions at 1.
- A transaction begins over both declared locations.
- A competing Host publication atomically changes both locations to `(2,2)` and advances both versions.
- The original transaction then reads both locations and must observe `(1,1)`, not a mixed pair assembled from different committed states.
- Its read-only Commit must detect that its declared snapshot is stale and return `ErrHostArgumentTransactionConflict`.
- The competing pair and versions must remain unchanged; no transaction writes are published.

This test makes the multi-location snapshot guarantee explicit. It complements the earlier single-location repeatable-read and two-location write-skew tests.

## Contract boundary

This is adapter conformance coverage using the synchronized test coordinator, not a claim that the interpreter itself implements Host storage isolation. The runtime contract requires `Begin` to establish one consistent snapshot for the entire declared location set. A real adapter must provide that guarantee using a native transaction, lock/version protocol, or equivalent mechanism.

No production implementation or public API changed.

## Verification

Not executed locally. Do not claim tests pass until CI reaches the Go test steps. Required checks remain `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.

## Commit

- `57ca58be8dd549b4382054544b41b08843287890`
