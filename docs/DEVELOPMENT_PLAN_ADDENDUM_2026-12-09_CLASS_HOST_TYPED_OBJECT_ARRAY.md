# Development addendum — Class Host typed object-array aliases

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_typed_object_array_alias_test.go` with `TestClassHostTypedObjectArrayAliasesCommitReplacementAndPreserveIdentity`.

The test supplies a Host-owned typed `Customer()` array through two ByRef aliases. The Class procedure receives a replacement object and performs object-reference replacement through one alias, then reads the newly staged reference through the second alias and stores it in another element.

Assertions cover:
- one shared array snapshot and one versioned CAS publication;
- exactly one Host Lease acquisition/release and no legacy write;
- both array elements refer to the exact replacement object instance;
- declared object type name and project-qualified identity remain intact;
- the committed array still validates against Host declaration metadata;
- both returned ByRef aliases expose the same final object references.

This closes an important gap between the prior UDT-array field mutation tests and typed object-array reference replacement: arrays of object references must preserve object identity and declared project identity, not merely array bounds and element values.

## Validation

The regression test is committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. GitHub Actions must be inspected before treating the test as passing.
