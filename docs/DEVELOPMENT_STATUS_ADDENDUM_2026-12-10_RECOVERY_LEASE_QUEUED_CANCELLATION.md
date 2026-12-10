# Development status addendum — 2026-12-10 recovery lease queued cancellation

## Change

Added `TestMutationBatchRecoveryLeaseCancellationWhileWaitingForGateDoesNotLeakWaiter` to `host_argument_transaction_mutation_batch_recovery_lease_test.go`.

The regression holds the operation lease with one owner, starts a second Acquire, waits until that call has entered the cancellable gate wait, and only then cancels its context. It verifies:

- the queued Acquire returns `context.Canceled`;
- the existing owner can still release normally;
- a subsequent Acquire and Release succeeds, proving the canceled waiter did not retain a local semaphore reference or poison the gate registry.

This complements the existing already-canceled and post-publication cancellation tests. It covers cancellation at the intermediate admission boundary, before the marker or fencing epoch is published.

## Commit

- `8bc6bf52a973255c5e9f1869ce69c544a8e25b5d` — queued recovery-lease cancellation regression.

## Validation

The change is committed to `main`. No local Go execution is available in this workflow. The latest observed Actions runs have failed before runner allocation (`runner_id=0`, empty step lists); this test is not claimed as compiled or passed. A fresh run for this commit has not yet appeared in the commit-run listing.

## Next

When a runner is available, execute this focused test repeatedly and under `-race`, then run the full Linux test/race/vet suite and Windows native Automation tests. Continue auditing cancellation and cleanup boundaries only after source-level validation is available.
