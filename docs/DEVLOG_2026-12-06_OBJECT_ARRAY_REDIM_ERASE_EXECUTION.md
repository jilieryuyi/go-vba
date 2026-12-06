# Development Log: Interpreter-Level Object Array ReDim and Erase

Date: 2026-12-06

## Scope

Extend object-array ownership coverage from Runtime value operations to actual VBA statement execution.

## Changes

Added `internal/interpreter/object_array_redim_erase_execution_test.go`.

### Statement lifecycle

`TestObjectArrayReDimPreserveAndEraseStatementsBalanceReferences` executes a VBA sequence that:
- declares a dynamic array;
- allocates it with `ReDim`;
- assigns two object elements with `Set`;
- shrinks it with `ReDim Preserve`;
- deallocates it with `Erase`;
- allocates it again;
- closes the evaluation context.

The test verifies that the array is allocated after the final ReDim and that all object-reference clones are balanced by releases after context teardown.

### Failed COM Release retry

`TestObjectArrayReDimPreserveRetriesFailedOldGraphRelease` injects a one-time failure into the release of the old array graph while executing the actual `ReDim Preserve` statement. It verifies that:
- the statement reports the cleanup failure;
- the replacement array remains committed;
- the old graph is retained in the variable cell's pending cleanup queue;
- context teardown retries the failed release;
- all object references are eventually balanced.

This protects the important commit/cleanup distinction: an assignment may have committed the replacement even when cleanup of the previous value reports an error.

## Validation

Committed but not executed locally. GitHub Actions on the previous commit returned failed jobs without step details, so no test pass is claimed.

Run:

```sh
gofmt -w internal/interpreter/object_array_redim_erase_execution_test.go
go test ./internal/interpreter -run 'TestObjectArrayReDim(PreserveAndEraseStatementsBalanceReferences|PreserveRetriesFailedOldGraphRelease)' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Continue with object arrays in fixed-size declarations and multi-dimensional Preserve truncation, then test Property Get returning UDTs and arrays that contain object references. Office object integration remains behind the Host Adapter boundary.
