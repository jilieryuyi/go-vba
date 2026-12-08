# P10-19 — Nested child cleanup retry through parent disposal

Date: 2026-12-09

## Change

Added `TestParentDisposalRetriesNestedChildEnvironmentCleanup` to exercise a two-level object ownership graph with an injected transient cleanup failure.

The parent owns a retained reference to the child. The child owns a Host object whose release fails once. The first parent release therefore enters child disposal, runs the child's one-shot `Class_Terminate`, and encounters the child's field-environment cleanup failure.

The regression test verifies:

- the failed child field release is surfaced through the parent release;
- the child is not marked disposed while its field cleanup remains pending;
- the parent is not marked disposed while the child reference lease remains retryable;
- a second parent release retries the same nested cleanup;
- the Host release is attempted exactly twice (one failed attempt and one successful retry);
- the child's termination callback is not replayed;
- both child and parent reach the disposed state before the context closes.

## Runtime invariant exercised

A parent environment must retain the child lease when child disposal fails. Retrying the parent teardown must resume the child cleanup transaction, not discard the failed child lease, decrement the child's reference count again, or rerun its lifecycle callback.

This test complements the existing parent/child termination-failure and mutually-owned-cycle coverage. It specifically exercises a resource-cleanup failure *inside the child*, rather than a failure returned by the child's `Class_Terminate`.

## Commit

- Nested parent/child cleanup regression: `24bab15`

## Verification

The updated test source was read back from `main`. No GitHub Actions run was associated with this commit at inspection time, and local Go test execution is unavailable in this session. Run:

```sh
gofmt -w internal/interpreter/class_runtime_test.go
go test ./internal/interpreter -run 'TestParentDisposalRetriesNestedChildEnvironmentCleanup|TestClassDisposalRetriesOwnedChildAfterTerminateFailure|TestMutuallyOwnedClassInstancesCanDisposeWithoutRecursiveReentry'
go test ./...
go test -race ./...
```
