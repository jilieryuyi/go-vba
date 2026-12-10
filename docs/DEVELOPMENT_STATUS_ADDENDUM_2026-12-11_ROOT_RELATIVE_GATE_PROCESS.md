# Root-relative Recovery Gate cross-process regression

Date: 2026-12-11

## Change

Added `TestRecoveryLeaseGateRootRelativeAcquisitionSerializesCompetingProcess` to `host_argument_transaction_mutation_batch_recovery_gate_test.go`.

The parent process acquires the operation gate through `acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot`. A child test process independently opens the same lease store and attempts to acquire the same root-relative gate. The child must observe the held lock and exit only after its bounded context expires.

This extends the existing cross-process gate test to cover the descriptor/root-identity-aware acquisition route introduced to prevent pathname replacement from redirecting lock creation.

## Commit

- `7c366fc2df8c5c3121f35deb453b3b997ca966fc` — root-relative gate contention regression.

## Validation boundary

The GitHub Actions workflow-run lookup returned no run for this commit, and no local Go execution is available in this workflow. The test is committed but not verified as passing. Do not infer a pass from the commit.

## Next

1. Obtain actionable Go 1.23 Linux and Windows runner execution.
2. Add deterministic root-replacement coverage around root-relative acquisition.
3. Audit recovery lease and receipt publication paths for remaining pathname-based operations that bypass the captured root identity.
