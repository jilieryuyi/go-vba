# Recovery lease ownership across class and context teardown

Date: 2026-12-09

## Changes

Added two integration regressions:

- `TestClassDisposeWaitsForRecoveryLeaseReleaseWithoutRepeatingRestore` in `internal/interpreter/class_dispose_waits_for_byref_recovery_test.go`.
- `TestContextCloseRetainsConstructedClassUntilRecoveryLeaseReleaseCompletes` in `internal/interpreter/context_byref_recovery_real_construction_test.go`.

The tests follow a real retained recovery lease across lifecycle boundaries:

1. Host restoration succeeds while releasing its recovery lease fails.
2. The task remains queued with `RestoreCompleted` and `RecoveryLeaseHeld`.
3. Class disposal or context teardown cannot discard the instance or its dependent Environment.
4. A later retry releases only the retained lease; it does not reacquire or repeat the Host restore.
5. Disposal/Close completes only after the recovery obligation is discharged.

The context-level test constructs the class through the production constructor, exercises the real Close barrier, explicitly retries context-owned instance recovery while the context is sealed, and then completes Close.

## Expected accounting

For each lifecycle test: recovery lease acquire = 1, Host restore write = 1, release attempts = 2. The first release fails; the second succeeds. Class_Terminate is not replayed during the disposal retry.

No production runtime code changed in this batch.

## Commits

- `7756ca510b4baddb4bb9d734c68d81c81af32727`
- `40a9ad998ec35e8c553996d4ed9cc4cbf4f52afe`

## Validation

The new source files were written through GitHub's contents API. No passing test execution is confirmed in this session. Run:

```sh
gofmt -w internal/interpreter/class_dispose_waits_for_byref_recovery_test.go internal/interpreter/context_byref_recovery_real_construction_test.go
go test ./internal/interpreter -run 'TestClassDisposeWaitsForRecoveryLeaseReleaseWithoutRepeatingRestore|TestContextCloseRetainsConstructedClassUntilRecoveryLeaseReleaseCompletes' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next

Exercise multiple class instances with distinct recovery leases where one instance remains blocked while sibling instances can safely finish disposal. Confirm reverse construction order, exactly-once Class_Terminate, and that no Environment is released while any child still retains an unresolved lease.
