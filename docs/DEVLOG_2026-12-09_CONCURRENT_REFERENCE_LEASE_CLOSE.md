# P10-20 — Concurrent reference-lease close guard

Date: 2026-12-09

## Change

Added `TestConcurrentReferenceLeaseCloseDoesNotEnterDisposalTwice`.

The test uses a blocking Host-owned resource so the first reference-lease close pauses while the instance is inside environment cleanup. A second goroutine-independent close attempt is then made against the same lease.

The regression asserts:

- the first close reaches resource cleanup;
- the concurrent close returns `ErrClassInstanceReleaseInProgress`;
- the Host cleanup callback is entered exactly once while the first close is blocked;
- the first close completes after the Host resource is released;
- the instance is disposed and later lease close is idempotent.

This tests the lease-level serialization boundary, not merely the instance disposal guard. The expected behavior is to reject reentrant/concurrent close promptly rather than wait while holding a lock that teardown callbacks could re-enter.

## Commit

- Concurrent lease close regression: `64e2f73`

## Verification

The test source was read back from `main`. No local Go test execution is available in this session. Run:

```sh
gofmt -w internal/interpreter/class_runtime_test.go
go test ./internal/interpreter -run 'TestConcurrentReferenceLeaseCloseDoesNotEnterDisposalTwice|TestParentDisposalRetriesNestedChildEnvironmentCleanup'
go test ./...
go test -race ./...
```
