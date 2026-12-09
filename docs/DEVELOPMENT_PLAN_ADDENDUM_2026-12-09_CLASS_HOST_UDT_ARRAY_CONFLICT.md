# Development addendum — Class Host UDT array CAS conflict

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_versioned_udt_array_conflict_test.go` with `TestClassHostVersionedUDTArrayConflictPreservesConcurrentHostReplacement`.

The test stages nested field mutations against a Host-owned typed UDT array, then simulates a concurrent Host-side replacement at the compare-and-write boundary. The adapter returns `runtime.ErrHostArrayVersionConflict` after publishing the newer external value.

Assertions verify that:
- the conflict reaches the Class Host invocation caller;
- exactly one snapshot and one CAS attempt occur;
- the argument Lease is released;
- no legacy write is attempted;
- the newer external UDT value (777) and version survive;
- the stale VBA-staged value is not blindly retried or written over the concurrent update.

This complements the successful Class Host UDT-array alias commit test with the negative concurrency path.

## Validation

The regression test is committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. GitHub Actions must be inspected before treating the test as passing.
