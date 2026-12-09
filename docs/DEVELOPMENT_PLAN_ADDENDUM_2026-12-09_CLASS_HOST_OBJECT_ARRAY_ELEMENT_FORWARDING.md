# Development addendum — nested ByRef forwarding for Host typed object-array elements

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_typed_object_array_element_forwarding_test.go` with `TestClassHostTypedObjectArrayElementByRefForwardingCommitsOnce`.

The test supplies one Host-owned, project-qualified `Customer()` array through two ByRef aliases. The outer Class procedure forwards an array element into a nested procedure's typed ByRef parameter, which replaces the object reference.

After the nested procedure replaces the first element, the outer procedure copies that refreshed element through the second ByRef alias into the second slot. This ensures the two-element assertions are backed by executed VBA statements rather than assuming an untouched slot changed.

The assertions cover the end-to-end success path:
- the nested element assignment publishes the replacement object instance;
- the two array aliases observe the same committed array value;
- the non-zero lower bound is preserved;
- Host metadata and project-qualified object declaration identity remain valid;
- the shared Host array is snapshotted and CAS-published exactly once;
- the Host Lease is acquired/released once, with no legacy write.

This complements the wrong-class rejection test: the same nested ByRef boundary now has explicit rejection and successful-publication coverage.

## Validation

The regression and this addendum are committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed.
