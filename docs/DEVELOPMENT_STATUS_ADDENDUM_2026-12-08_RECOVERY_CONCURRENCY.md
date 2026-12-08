# Development status addendum — concurrent commit recovery (2026-12-08)

## Problem

Two recovery workers can read the same durable `CommitDecided` operation and both invoke the publisher. The publisher contract is idempotent by stable OperationID. The first worker may persist `Committed`; the second worker's compare-and-transition then observes a state conflict even though the same operation has already reached the exact committed result.

## Change

- [x] When the final compare-and-transition fails, re-read the authoritative registry state.
- [x] Validate the reread resolution against the requested domain, operation ID, and fingerprint.
- [x] Treat the race as successful only when the registry is already `Committed` with the identical result token.
- [x] Preserve the conflict when the committed token differs or the state is not committed.
- [x] Add a two-worker barrier test that forces both workers to enter the idempotent publisher before either can transition the registry.

Files:
- `host_argument_transaction_recovery_coordinator.go`
- `host_argument_transaction_recovery_coordinator_concurrency_test.go`

Commits:
- `1da7cb32a502b07227e53bfccd8d408f0170a90b` — converge identical concurrent recovery completion.
- `92b432c48aac6fcb262fd35c978e0451fce6559b` — add concurrent recovery regression.

Validation is pending CI execution. The publisher may still be called by multiple recovery workers; it must remain idempotent by OperationID. This change makes the registry outcome converge and does not claim exactly-once external side effects.
