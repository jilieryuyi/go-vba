# GoVBA continuation — 2026-12-11

## Nested joined-error precedence regression

Added `TestMapErrorNestedJoinKeepsPrimaryRuntimeErrorAndAllCleanupCauses` to `internal/runtime/errors_wrapped_host_test.go`.

The regression composes:
- a primary typed `RuntimeError` (VBA error 35) wrapped by an execution adapter;
- a rollback `HostError` joined with that operation failure;
- a second Close `HostError` joined at the outer evaluation-teardown boundary;
- a generic `fmt.Errorf` wrapper around the outer join.

The assertions require the procedure's VBA error number, description, and source to remain authoritative; both cleanup HostErrors and all underlying causes must remain discoverable through `errors.As` / `errors.Is`; and the mapped RuntimeError's CallStack must be copied rather than aliasing the original.

This extends the existing direct-join and wrapped-join cases into a nested aggregation tree. It is a regression specification, not a claimed test pass.

## Validation status

The latest observed GitHub Actions run for the prior main commit failed before reporting any steps: both Ubuntu and Windows jobs had empty step lists and no runner assignment. This is infrastructure-shaped, non-diagnostic output; it does not establish a source failure or a successful build. The new test has not been executed in this editing pass.

Required validation on a functioning runner:
1. `go test ./internal/runtime -run 'TestMapError(NestedJoin|KnownPrimary|UnclassifiedFirstJoin|PreservesEveryHostError)'`
2. `go test ./...`
3. `go test -race ./...`
4. Windows native Automation tests.

## Next

Continue the cleanup aggregation audit, especially boundaries that combine operation, rollback, object-release, and Close failures. Preserve the first authoritative VBA operation outcome while retaining every cleanup diagnostic. Do not broaden precedence rules for unclassified adapter errors without a compatibility regression.
