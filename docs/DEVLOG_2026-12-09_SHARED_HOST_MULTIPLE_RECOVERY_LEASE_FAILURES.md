# P10 — Multiple failed recovery leases for shared Host state

Date: 2026-12-09

## Change

Added `TestByRefRecoveryRetainsAllFailedIndependentLeasesForSharedHostState` to `internal/interpreter/class_byref_recovery_shared_host_lease_test.go`.

Two distinct Host argument references address one shared backing value. Each recovery task owns an independent lease token, and both release callbacks fail on their first attempt.

The regression verifies:

- Both compensation writes are completed in the original ordered batch.
- Both independent lease-release failures remain discoverable through the returned error.
- Both recovery tasks remain queued with `RestoreCompleted`, `RecoveryLeaseHeld`, and release-error state.
- A later retry releases both retained tokens without reacquiring leases or repeating either Host write.
- Shared backing state remains at the final ordered restore value throughout lease-only retries.

Expected counts: after the first pass, acquire/write/release = 2/2/2; after retry = 2/2/4.

This is test-only coverage; no production runtime behavior changed.

## Commit

- `671c5711621006ca50e93c82654d8830dd5fdfbf`

## Verification

The file was read back from GitHub after commit. No successful Go test execution has been observed yet. The previous Actions failures returned expired/unavailable job log blobs; they did not provide actionable compiler or test output. Local Go execution remains unavailable in this session.

Required validation:
```sh
gofmt -w internal/interpreter/class_byref_recovery_shared_host_lease_test.go
go test ./internal/interpreter -run 'TestByRefRecovery(UsesIndependentLeaseTokensForSharedHostState|RetainsAllFailedIndependentLeasesForSharedHostState)' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Next boundary

After executable validation, exercise the same retained-lease obligations through class-instance disposal and EvaluationContext.Close, ensuring a failed recovery lease blocks final disposal without replaying already completed Host restores.
