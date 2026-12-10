# WAL compact/reopen fencing high-water regression — 2026-12-10

## Coverage added

Added `TestWALRegistryCompactCheckpointPreservesFencingEpochHighWater` to the WAL-backed operation-registry adapter tests.

The test:

1. Reserves an operation.
2. Publishes epoch 7 and records the irreversible CommitDecided state under epoch 7.
3. Advances ownership to epoch 9.
4. Publishes a compact Snapshot v2 checkpoint.
5. Closes and reopens the WAL-backed Registry.
6. Verifies the compacted snapshot restored CommitDecided, the commit-decision marker, and epoch 9.
7. Proves epoch 7 cannot publish Committed after reopen.
8. Proves epoch 9 can publish the final result.

This checks that the fencing high-water mark survives the snapshot compaction boundary, not only ordinary WAL replay.

## Scope

This test validates durable Registry state. It does not establish atomic fencing of external Host side effects; the Host adapter still must compare the active owner token and epoch as part of its own compare-and-apply operation.

## Validation status

Committed to the default branch. CI results must be inspected; no local test execution or passing CI claim is implied.
