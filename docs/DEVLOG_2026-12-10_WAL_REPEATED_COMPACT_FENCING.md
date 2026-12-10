# Repeated Snapshot v2 compaction preserves fencing epoch — 2026-12-10

## Regression added

Added `TestWALRegistryRepeatedCompactPreservesFencingEpochHighWater`.

The test drives a single operation through this durable sequence:

- Reserve at sequence 1.
- Publish fencing epoch 7.
- Transition Prepared -> CommitDecided at epoch 7.
- Compact to Snapshot v2 (baseline boundary 3).
- Publish epoch 9 as a post-baseline WAL tail event (sequence 4).
- Compact again, forcing Snapshot v2 baseline extension from the previous compact baseline plus its validated tail.
- Close and reopen the Registry.

After recovery, the test requires CommitDecided, irreversible commit-decision evidence, and epoch 9. Epoch 7 must be rejected; epoch 9 must be allowed to finish the commit.

This specifically covers a fencing high-water update that occurs *between* two compact operations, rather than only checking an epoch already present in the first compacted baseline.

## Scope and validation

The regression exercises the Snapshot v2 repeated-compaction path and Registry replay. It does not establish cross-process behavior or atomic coupling with external Host side effects. No local execution or passing CI claim is implied.
