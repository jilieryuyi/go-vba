# Development log — Cross-process Host fencing

Date: 2026-12-11

## Change

Added `host_argument_transaction_mutation_fencing_process_test.go` with `TestFencingRejectsResumedOldProcessAtHostWriteBoundary`.

The test starts a real child test process. The child:
1. acquires operation recovery lease epoch 1;
2. initializes a file-backed Host record with its ownership token and epoch;
3. reads the Host state and pauses before the mutation write.

The parent simulates lease reclamation and acquires epoch 2, then atomically updates the Host record to the successor token, epoch, and an external state. It resumes the old process. The old process attempts the Host write with epoch 1 and must be rejected at the same cross-process lock boundary that protects the Host record.

Assertions verify:
- the old process receives `ErrHostArgumentTransactionMutationStaleFencingEpoch`;
- the successor token and epoch remain authoritative;
- the successor's Host state is not overwritten;
- no mutation is applied by the stale worker.

The test deliberately models a delayed stale request surviving lease reclamation. It demonstrates why Host-side atomic fencing is required even when the lease and receipt layers already reject stale owners.

## Commit

- `e88ba87` — initial cross-process Host-boundary fencing test.
- Follow-up commit records the delayed-request scenario precisely.

## Validation

The GitHub Actions run for the initial test reported failure, but its jobs expose no runner or steps, the step API returns an empty list, the artifact list is empty, and the log download endpoint returns `BlobNotFound`. No successful Go test execution is confirmed. The test still requires execution on both Linux and Windows runners, especially because it uses cross-process file locking and atomic file replacement.
