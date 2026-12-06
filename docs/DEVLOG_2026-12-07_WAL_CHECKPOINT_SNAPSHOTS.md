# 2026-12-07 — WAL checkpoint snapshots and recovery

## Implementation

Added `HostArgumentTransactionRegistryWAL.Checkpoint`.

Checkpoint now:
1. reloads and validates the current snapshot plus journal;
2. serializes the complete validated history into a versioned snapshot envelope;
3. protects the snapshot payload with CRC32;
4. writes the snapshot through a same-directory temporary file, syncs it, and atomically renames it into place;
5. truncates and syncs the active WAL only after snapshot publication.

The snapshot intentionally retains the complete event history. This keeps the existing transition-history validator authoritative and allows a pre-truncation WAL to be compared against the snapshot after a crash. It bounds the active WAL file but does not yet prune historical events or reduce total retained history size. A compact latest-state checkpoint requires a baseline-aware transition validator and is a separate follow-up.

Replay supports both an empty post-checkpoint WAL and an old WAL prefix left behind if a crash occurred after snapshot publication but before truncation. Overlapping frames must match the snapshot exactly; new frames must continue from the snapshot sequence.

Added `WALHostArgumentTransactionOperationRegistry.Checkpoint` so callers using the durable Registry interface can trigger the checkpoint without reaching into the WAL field.

## Tests

Added `host_argument_transaction_registry_wal_checkpoint_test.go`:
- checkpoint truncates the active WAL and preserves all records through reopen;
- repeated checkpoint and append continue sequence numbering;
- a pre-truncation WAL prefix is safely reconciled against the published snapshot;
- a corrupted snapshot is rejected as WAL corruption.

Added `host_argument_transaction_registry_wal_adapter_checkpoint_test.go`:
- the Registry checkpoint preserves committed operation state and ResultToken across reopen.

## Validation

The latest GitHub Actions attempts still fail before runner provisioning: both Linux and Windows jobs have no runner ID, no steps, and no logs. No Go formatting, test, race, or vet result is available for this change. The source changes are committed, but they must be treated as unverified until a runner executes the workflow.

## Remaining engineering work

- Add directory metadata durability for snapshot publication with platform-appropriate handling.
- Add fault injection for snapshot write/rename/truncate/sync failure boundaries.
- Replace full-history snapshots with compact per-operation baselines only after introducing correct baseline-aware transition validation.
- Continue to state explicitly that WAL locking is process-local, not cross-process.
