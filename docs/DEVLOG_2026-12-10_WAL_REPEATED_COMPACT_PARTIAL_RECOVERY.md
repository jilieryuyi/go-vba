# Repeated Compact partial-truncation recovery — 2026-12-10

## Regression added

Added `TestWALRegistryRepeatedCompactPartialTruncateRecoversSnapshotAndOverlappingTail`.

The test builds a Snapshot v2 baseline at sequence 3 with a fenced operation in CommitDecided at epoch 7. It then appends two events after that baseline: epoch 9 for the fenced operation (sequence 4), and a second Prepared operation (sequence 5). A second Compact publishes the new baseline through sequence 5.

To model an interrupted second truncation, the test restores only the first complete frame from the old tail (sequence 4). Reopening must:

- accept the old-tail overlap against the previous baseline boundary;
- trust the already-published sequence-5 snapshot, including the second operation;
- preserve the fenced operation at epoch 9 and its irreversible commit-decision evidence;
- reject epoch 7 and permit epoch 9 to commit.

This combines repeated Snapshot v2 baseline extension, old-tail overlap recovery, and partial truncation in one Registry-level regression.

## Scope and validation

The scenario is a deterministic file-image crash simulation. It is not a subprocess power-loss test and does not prove atomic coupling with external Host side effects. No local test execution or passing CI claim is implied.
