# Development log — default-member ByRef storage identity

Date: 2026-12-08

## Change

Extended `TestHostDefaultMemberNamedByRefAliasesShareCallerStorage` in `internal/interpreter/host_member_test.go`.

The test now passes the same caller variable to two named arguments and a distinct variable to a third. In addition to observing the two writes through the shared variable, it checks the `ArgumentReferenceIdentity()` contract:

- repeated references to the same variable return the same non-empty identity;
- a reference to a different variable returns a different identity.

This verifies both alias preservation and separation of distinct storage locations at the Host boundary.

## Commit

- `1ba5ee8333c09362999bb62a1fe0dfcbd8df5ad6`

## Validation

No successful Go test execution is available. Recent GitHub Actions runs are failing at job setup with `steps: null` and no logs, rather than reporting a Go compiler or test failure. Treat the test as committed but unverified until a runner executes the job.

## Next work

Continue with nested assignable arguments (property/array/UDT field) and verify that resolving the l-value evaluates receivers and indices once. Add failure-path coverage for Host setter errors and ensure captured references remain safe through cleanup and retry.
