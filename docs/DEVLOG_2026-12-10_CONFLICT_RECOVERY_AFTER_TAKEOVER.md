# Conflict recovery after lease takeover

Date: 2026-12-10

## Change

Added `host_argument_transaction_mutation_batch_conflict_takeover_test.go` with `TestMutationBatchConflictAfterLeaseTakeoverPersistsSuccessorEpochAndStopsDependents`.

The regression creates an epoch-1 Applying receipt, simulates externally verified predecessor termination, and acquires the operation at epoch 2. The successor then re-observes a Host state that is neither ExpectedBefore nor ExpectedAfter.

Assertions cover the complete fail-closed boundary:

- The Applying receipt is advanced to successor epoch 2 before Host re-observation.
- The unexpected Host state is persisted as terminal Conflict at epoch 2.
- The batch returns the conflict error and does not create the dependent mutation's receipt.
- No Host Apply call is made; the third-party state is not overwritten.
- The predecessor's epoch-1 guarded store cannot publish a terminal Conflict receipt after takeover.
- The durable journal still contains the successor's Conflict receipt.

## Validation

The test has been committed but has not been executed locally. Previous Actions runs failed before runner allocation; inspect the run triggered by this commit before making any test-pass claim.
