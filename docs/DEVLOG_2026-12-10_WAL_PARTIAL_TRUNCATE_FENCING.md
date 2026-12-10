# WAL partial-truncation fencing recovery — 2026-12-10

## Regression added

Added `TestWALRegistryCompactPartialTruncateFailurePreservesFencingEpoch` to the WAL-backed operation registry tests.

The test establishes this durable sequence:

- Reserve at sequence 1.
- Publish epoch 7.
- Record CommitDecided under epoch 7.
- Advance the recovery owner high-water mark to epoch 9.
- Publish the compact snapshot, then inject a truncation failure leaving a one-byte WAL residue.
- Close and reopen the registry.

After recovery, the test verifies that the snapshot restores CommitDecided, the irreversible commit marker, and epoch 9. Epoch 7 is rejected; epoch 9 can complete the commit.

This specifically covers the snapshot-published / WAL-partially-truncated crash window with a fencing epoch, complementing the successful compact/reopen regression.

## Validation boundary

The test exercises Registry persistence and replay. It does not prove that external Host side effects atomically validate both owner token and epoch.

CI must be inspected independently. No local test run or passing CI claim is implied.
