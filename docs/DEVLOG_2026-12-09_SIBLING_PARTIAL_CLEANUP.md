# P10-22 — Partial cleanup across sibling objects

Date: 2026-12-09

## Change

Added `TestParentDisposalRetriesFailedSiblingChildrenWithoutRepeatingSuccessfulSibling`.

The ownership graph contains one parent and three child instances:

- Child A owns a Host cleanup probe that fails once.
- Child B owns an independent Host cleanup probe that fails once.
- Child C owns a probe that closes successfully on the first attempt.

The test verifies that parent teardown attempts every sibling even after earlier failures, that A and B remain retryable, and that C is fully disposed on the first pass. Retrying parent disposal must retry only A and B; C's successful cleanup callback must not run a second time.

It also checks that all four one-shot `Class_Terminate` states remain recorded and that the parent is disposed only after all children finish.

## Commit

- Sibling partial-cleanup regression: `cecf5f0`

## Verification

The test change was committed to `main`. It has not been executed locally in this session. Earlier CI runs on this branch have failed, and the job log endpoint was not returning usable logs; do not treat this new regression as passing until the Go test suite runs successfully.

Suggested commands:

```sh
gofmt -w internal/interpreter/class_runtime_test.go
go test ./internal/interpreter -run 'TestParentDisposalRetriesFailedSiblingChildrenWithoutRepeatingSuccessfulSibling|TestParentDisposalRetriesThreeLevelGrandchildCleanup'
go test ./...
go test -race ./...
```

## Next boundary

Investigate whether sibling cleanup ordering is deterministic or intentionally unspecified. Then cover multiple failures within one child environment (field, static local, and event/resource leases) while sibling cleanup continues.
