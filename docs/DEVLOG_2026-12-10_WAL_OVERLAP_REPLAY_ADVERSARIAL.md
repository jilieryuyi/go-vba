# WAL Snapshot v2 overlap replay adversarial coverage

Date: 2026-12-10

## Change

Added two replay-level regressions in `host_argument_transaction_registry_wal_snapshot_v2_overlap_test.go`:

- `TestCompactWALReplayRejectsChangedRecordAtMatchingOverlapSequence` constructs a valid checksummed frame with the expected sequence but substitutes a different operation record. Replay must reject it as WAL corruption rather than treating sequence continuity as proof of overlap identity.
- `TestCompactWALReplayRejectsChecksumCorruptionInTruncatedOverlapFrame` injects an invalid checksum into a complete frame at the compact snapshot boundary. Replay must reject the frame before considering truncation recovery.

The existing lower-level overlap tests remain in place; these additions exercise the actual `replayCompactSnapshotTail` path.

## Validation

The tests are committed but have not been executed locally. GitHub Actions runner diagnostics must be checked; no passing test result is claimed.

## Commit

- `2c09cf86e64a613877aa9e8abde81d0483c61c4a` — replay-level adversarial overlap tests.
