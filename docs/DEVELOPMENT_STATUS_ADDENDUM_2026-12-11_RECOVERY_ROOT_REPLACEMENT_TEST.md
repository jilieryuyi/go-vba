# Recovery Lease root replacement regression — 2026-12-11

- Added `host_argument_transaction_mutation_batch_recovery_root_identity_test.go`.
- The regression opens a lease store, acquires an active lease, renames the original root directory, installs a different directory at the configured pathname, and verifies that Acquire, CurrentFencingEpoch, active-owner validation, verified stale cleanup, and Release all fail closed.
- The replacement directory contains a sentinel whose bytes must remain unchanged.
- The test restores the original directory identity and verifies that the previously rejected Release remains retryable and succeeds exactly once.
- Commit: `bbe35a0f7311312c0d190546b0ba4104f61a5c55`.
- GitHub Actions run `48666886263` is queued at the latest observation. Earlier run `48666741412` completed as failure with both jobs exposing no steps or logs; this is not evidence of a Go test failure.
- This regression validates the existing root-identity guard. It does not implement directory-handle-relative operations and does not close hostile concurrent parent-directory replacement races.
