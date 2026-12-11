# Recovery Lease Release across root replacement

Date: 2026-12-11

## Regression added

Added `TestFileMutationBatchRecoveryLeaseReleaseFailsClosedAcrossRootReplacementAndRetriesAfterRestore` in `host_argument_transaction_mutation_batch_recovery_lease_test.go`.

The test exercises the public lease lifecycle:

1. Open a file-backed recovery lease store and acquire a lease.
2. Rename the configured root directory while the lease is active.
3. Create a different directory at the original configured path.
4. Call Release and require it to fail closed.
5. Verify the replacement directory remains untouched and the original lease marker remains in the renamed original directory.
6. Restore the original directory identity at the configured path.
7. Retry Release and require successful marker removal; a repeated Release must remain idempotent.

This documents the current contract: root identity mismatch must not redirect cleanup to a same-named replacement. Release remains retryable after the original root identity is restored. It does not yet implement a retained root handle that would allow Release to complete while the original root remains renamed.

## Validation

Commit: `7c5634dea8501597c8666d7e6c1173703bdf33ce`.

Push run #23074 (`48734656795`) initially marked both Go 1.23 jobs failed with `steps: null` and `logs_url: null`. Failed jobs were re-queued using GitHub's rerun operation; validation is pending until the rerun produces actionable job steps/logs and a passing conclusion.

Do not count the test as passing until it has executed on both supported validation paths. Continue to run formatting, full Go tests, race checks where supported, vet, and Windows native validation.
