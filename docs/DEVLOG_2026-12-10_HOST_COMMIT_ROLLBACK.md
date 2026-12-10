# Host transaction fixture rollback on durable commit failure (2026-12-10)

## Change

Added `TestAtomicMutationTestStoreRollsBackMemoryWhenDurableCommitFails` to the restartable Host atomic-mutation contract fixture.

The fixture now routes persistence through `commitLocked`. It snapshots all transaction-owned fields before persistence and restores them if the durable commit reports an error. The test injects a commit failure after the adapter has entered the mutation path and verifies:

- ExpectedBefore remains authoritative in memory.
- ownership token and fencing epoch do not advance;
- applied-side-effect count and idempotency outcomes remain unchanged;
- no initial durable snapshot is left behind;
- a later retry commits ExpectedAfter and one idempotency outcome;
- a fresh store instance reopens that committed result.

## Scope

This is a test-fixture contract check, not a production Host store implementation. The fixture's persistence error is injected before the filesystem publication sequence; it does not prove rollback after an ambiguous post-rename directory-sync failure. A production Host must provide a real transaction that atomically commits side effects and the idempotency ledger. A process-local mutex is not cross-process serialization.

## CI

The preceding receipt-sync workflow and its retry both failed. Job log retrieval returned `BlobNotFound`, preventing diagnosis. The new commit's workflow must be inspected separately; no local test result is claimed.
