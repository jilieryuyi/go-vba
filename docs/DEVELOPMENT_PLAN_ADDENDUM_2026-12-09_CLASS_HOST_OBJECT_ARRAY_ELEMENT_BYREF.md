# Development addendum — Class Host typed object-array element ByRef validation

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_typed_object_array_element_byref_test.go` with `TestClassHostTypedObjectArrayElementByRefRejectsWrongClassWithoutCommit`.

A Host-owned `Customer()` array enters a Class procedure through two ByRef aliases. The Class procedure forwards an element reference to another ByRef procedure whose body attempts to assign a newly created `WrongCustomer` instance.

The regression asserts that the element's declared object constraint survives the array-element-to-procedure-argument boundary:
- the incompatible assignment returns `ErrObjectTypeMismatch`;
- the Host Lease is acquired and released exactly once;
- one shared versioned snapshot is taken, but CAS is never attempted;
- no legacy write occurs and the Host version is unchanged;
- the original Host element instance and its declared metadata remain intact.

This complements successful object-array replacement and concurrent-CAS-conflict coverage. It verifies that nested ByRef forwarding cannot bypass typed object-array element validation or publish a partially mutated array.

## Validation

The test and this addendum are committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. Inspect Actions for the final status commit.
