# Development addendum — Class Host versioned UDT array ByRef aliases

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_versioned_udt_array_alias_test.go` with `TestClassHostVersionedUDTArrayAliasesCommitNestedFieldMutationOnce`.

The test registers a real VBA UDT declaration, builds a Host-owned array whose element default and element value carry the declaration identity, and passes the same logical array into a Class procedure through two wrappers. The first wrapper supplies the argument Lease; the second supplies versioned snapshot/compare-and-write capability.

The Class procedure mutates the nested UDT field through both ByRef array aliases. Assertions cover:
- UDT declaration identity and field shape are preserved;
- negative lower bound remains unchanged;
- the two aliases observe one shared staged array and both updated arguments report the same final field value;
- one Lease, one versioned snapshot, and one CAS are used;
- no legacy Host write is performed.

This extends the earlier Long-array transaction tests to typed UDT array elements and nested field mutation within Class member invocation.

## Validation

The regression test is committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. GitHub Actions must be inspected before treating the test as passing.
