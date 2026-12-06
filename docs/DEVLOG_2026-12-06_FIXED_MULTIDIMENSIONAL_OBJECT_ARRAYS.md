# Development Log: Fixed and Multidimensional Object Array Ownership

Date: 2026-12-06

## Scope

Extend interpreter-level COM object reference accounting to fixed-size arrays and multidimensional arrays resized with ReDim Preserve.

## Changes

Added `internal/interpreter/object_array_fixed_erase_multidimensional_preserve_test.go`.

### Fixed-size Erase

`TestFixedObjectArrayEraseReleasesElementsAndPreservesAllocation` executes a fixed-size Object array, assigns two object elements, and executes `Erase values`. It verifies:
- fixed-size array storage remains allocated;
- both elements reset to `Nothing`;
- object references are balanced after evaluation-context teardown.

This distinguishes fixed-size array Erase semantics from dynamic-array Erase, which deallocates dimensions.

### Multidimensional Preserve

`TestMultidimensionalObjectArrayReDimPreserveReleasesOnlyTruncatedElements` executes a two-dimensional dynamic object array and shrinks its final dimension with `ReDim Preserve`. It reads the retained elements to ensure they still carry object references, then erases the array and verifies total AddRef/Release balance.

The test exercises the language statement path rather than directly invoking Runtime array methods.

## Validation

Committed but not executed locally. No CI result was available at the time of this log entry.

```sh
gofmt -w internal/interpreter/object_array_fixed_erase_multidimensional_preserve_test.go
go test ./internal/interpreter -run 'Test(FixedObjectArrayEraseReleasesElementsAndPreservesAllocation|MultidimensionalObjectArrayReDimPreserveReleasesOnlyTruncatedElements)' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next work

Investigate Property Get ownership transfer for UDT and array return values containing Automation object references. Continue to keep host-specific Office integration outside the language Runtime and behind the Host Adapter.
