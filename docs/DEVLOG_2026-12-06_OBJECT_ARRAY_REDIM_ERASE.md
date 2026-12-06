# Development Log: Object Array ReDim Preserve and Erase Ownership

Date: 2026-12-06

## Scope

Add direct ownership accounting for dynamic object arrays when ReDim Preserve shrinks the array and Erase deallocates it.

## Change

Added `TestObjectArrayReDimPreserveShrinkAndEraseBalanceOwnedReferences` in `internal/interpreter/object_array_redim_erase_ownership_test.go`.

The test:
- creates a dynamic array with two independently owned object elements;
- shrinks it with ReDim Preserve;
- verifies the retained element remains readable;
- closes the old array and confirms both old element references are released;
- obtains and releases an independently owned element snapshot;
- erases the shrunken dynamic array and verifies it becomes unallocated;
- closes the pre-Erase value and confirms the retained element is released exactly once;
- checks total AddRef and Release counts balance.

This specifically tests the ownership contract at the value-container boundary. The interpreter variable assignment path is responsible for committing the new array and closing the replaced old array; the test exercises the runtime array operations and their owned-reference results without conflating that assignment path with the array's own semantics.

## Validation

Committed but not executed in this environment.

```sh
gofmt -w internal/interpreter/object_array_redim_erase_ownership_test.go
go test ./internal/interpreter -run 'TestObjectArrayReDimPreserveShrinkAndEraseBalanceOwnedReferences' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Add interpreter-level tests for the actual ReDim and Erase statements with object arrays, including failure while closing the replaced array. Then cover fixed arrays and multi-dimensional truncation. Continue to keep Office integration behind the future Host Adapter.
