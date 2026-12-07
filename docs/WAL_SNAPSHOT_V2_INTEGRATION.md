# WAL Snapshot v2 integration contract

## Current behavior that must remain stable

The existing `Checkpoint()` writes a v1 snapshot containing the complete ordered WAL history. `Entries()` returns that complete history, including records already covered by checkpoints. This is observable API behavior and is used by existing recovery and adapter code. Replacing the v1 payload with a compact baseline while silently returning only a suffix from `Entries()` would be a breaking semantic change.

Snapshot v2 stores a compact latest-record baseline, a global sequence high-watermark, and a prefix digest. The baseline is sufficient to continue validating future transitions and to serve `CurrentRecords()`, but it cannot reconstruct superseded historical records.

## Required API boundary

The `CompactCheckpoint()` implementation and recovery path are present, but destructive execution is deliberately gated off by default until Linux and Windows run the recovery tests successfully. The full-history `Checkpoint()` remains v1-only and returns `ErrHostArgumentTransactionWALHistoryUnavailable` after history has been compacted.

- Keep `Checkpoint()` as the history-preserving v1 operation until a separately versioned compatibility decision is made.
- When its internal validation gate is enabled, `CompactCheckpoint()` publishes v2 and truncates only after snapshot publication/directory sync; it can be repeated using the prior baseline plus retained WAL tail. The gate is currently disabled for normal callers.
- `Checkpoint()` refuses to serialize a partial tail as if it were a complete v1 history.
- Expose the compact baseline/high-watermark and the retained WAL tail through explicit APIs.
- If full history has been compacted, `Entries()` returns `ErrHostArgumentTransactionWALHistoryUnavailable` (not a partial slice that looks complete). `CurrentRecords()` continues to expose the compact projection.
- `CurrentRecords()` must continue to work from the compact baseline plus validated tail.
- Existing v1 snapshots remain readable. Snapshot v2 decoding is strict and version-dispatched. The payload carries the previous baseline as well as its sequence/digest boundary so repeated compact-checkpoint crash recovery can validate the old WAL tail.

## Recovery and crash ordering

The compact checkpoint protocol must follow this order:

1. Validate the current baseline plus complete tail and compute the new compact baseline.
2. Extend the digest from the previously trusted sequence/digest boundary over exactly the newly covered tail.
3. Publish the v2 snapshot to a temporary file; write all bytes and sync the file.
4. Atomically rename the temporary file to the snapshot path.
5. Sync the containing directory on platforms that support directory fsync.
6. Only then truncate the WAL and sync the WAL file.
7. On reopen, accept an empty/post-truncate WAL, the original sequence-one WAL prefix, or the previous compact-baseline tail. The v2 payload retains the previous baseline so a pre-truncation tail can be transition-validated, digest-checked, and reduced back to the exact published baseline. Reject incomplete overlaps.

A failure before snapshot publication must leave the WAL untouched. A failure after publication but before durable WAL truncation must be recoverable from snapshot + overlapping WAL. A failure during/after truncation must reopen from the published snapshot and validated tail.

## Digest and trust boundary

The prefix digest is an integrity chain, not an authentication mechanism. It detects accidental changes and verifies overlap only when the old WAL prefix is available. The snapshot envelope checksum detects payload corruption but is not a signature. The trusted baseline is established by a snapshot produced from a fully validated history; a standalone compact baseline cannot independently prove the historical transitions that led to its latest records.

## Compatibility and acceptance tests

Before enabling compact checkpointing by default, add tests for:

- v1 snapshot read compatibility and v2 snapshot strict decoding;
- full-history API behavior before compaction and explicit unavailable-history behavior after compaction;
- repeated compact checkpoints with previous sequence/digest chaining;
- crash after snapshot rename but before directory sync;
- crash after durable snapshot publication but before WAL truncate;
- partial/failed WAL truncate and failed WAL sync;
- overlap verification against the exact prefix digest;
- corrupt, stale, rolled-back, same-sequence/different-digest, and truncated snapshots;
- append and CurrentRecords after reopen from compact baseline plus tail.

The production gate remains closed: no compact WAL truncation is allowed until these cases pass on Linux and Windows. Windows directory-entry durability needs a native implementation if stronger guarantees than the portable Go API can provide.


## Implemented integration slice (2026-12-07)

- `loadWALSnapshot()` dispatches v1 and v2 envelopes. V1 restores complete history; v2 restores the compact baseline and marks history enumeration unavailable.
- `replayAndRepairTail()` delegates v2 recovery to `replayCompactSnapshotTail()`, which validates the original full overlap or the previous-baseline tail, checks the digest and rebuilt baseline, and then validates any post-baseline append tail.
- `CompactCheckpoint()` is implemented but fails closed by default with `ErrHostArgumentTransactionWALCompactCheckpointUnverified`. Tests can exercise the internal enabled path; the gate must not be opened for normal use until supported-platform validation succeeds. After compaction, `Entries()` returns the history-unavailable sentinel while `CurrentRecords()` and append remain usable.
- `Checkpoint()` explicitly refuses to create a v1 snapshot from an incomplete v2 tail.
- Automated tests were added for first/repeated compaction, reopen, history API semantics, and crash after publishing a repeated compact snapshot but before truncating its prior tail. These tests have not yet executed successfully in CI.


## Partial WAL truncation recovery

A crash may leave only a contiguous prefix of the pre-compaction WAL after the v2 snapshot has already been atomically published and its directory synchronized. Recovery now accepts and discards a shorter valid prefix when it begins at sequence one, or at the previous compact baseline's next sequence. The v2 snapshot is authoritative in this window because publication and directory durability precede destructive truncation. Complete overlap is still fully checked against the digest and rebuilt baseline; malformed complete frames, invalid transitions, unexpected starting sequences, and digest mismatches remain corruption errors.

The production compact-checkpoint gate remains closed until the Linux and Windows test suite has actually executed and passed.

## Multi-instance compact checkpoint coverage

Compact checkpoint operations and appends are serialized through the shared process-local path lock. Added regression coverage for a WAL handle opened before another handle compacts: the stale handle must observe the new v2 snapshot before assigning its next sequence. Also added concurrent compact-checkpoint coverage across two open handles. These are committed tests, not yet confirmed by CI execution.


## WAL path identity and lock coordination

WAL open now resolves existing file symlinks and resolves the parent directory for not-yet-created journals before obtaining the process-local path lock. This prevents two handles opened through different symlinked directory aliases from bypassing the same in-process serialization boundary. The WAL-backed operation-registry adapter also keys its read/modify/write lock from the resolved WAL path. This remains process-local coordination; cross-process writers are not supported.


## Partial initial-overlap semantic validation

When a newly published compact snapshot is followed by a surviving sequence-one WAL prefix shorter than the snapshot baseline, recovery now validates the complete surviving prefix with `ValidateHostArgumentTransactionRegistryWALEntries` before discarding it as a truncation residue. A checksum-valid frame sequence that violates registry transition rules is therefore rejected as corruption rather than hidden by the authoritative snapshot. A regression test constructs an individually valid `Committed` record that illegally skips the required transition and verifies that recovery rejects the partial overlap.
