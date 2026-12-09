# Development addendum — Class Host typed object-array CAS conflict

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_typed_object_array_conflict_test.go` with `TestClassHostTypedObjectArrayConflictPreservesConcurrentHostReplacement`.

The test stages object-reference replacement through two aliases of one Host-owned typed `Customer()` array. At the CAS boundary, the wrapper simulates an out-of-band Host update and returns `runtime.ErrHostArrayVersionConflict`.

Assertions verify:
- the conflict propagates from the Class invocation;
- the Host Lease is acquired and released exactly once;
- exactly one versioned snapshot and CAS attempt occur, with no legacy write;
- the concurrent Host version remains published;
- both elements retain the exact concurrently supplied object instance;
- the committed Host array still validates against its declared object type and project-qualified identity.

This complements the successful typed-object-array alias test: success must publish the staged object references, while conflict must preserve the newer Host-owned references without replay or blind overwrite.

## Validation

The regression test is committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. Inspect Actions for any run associated with the final status commit.
