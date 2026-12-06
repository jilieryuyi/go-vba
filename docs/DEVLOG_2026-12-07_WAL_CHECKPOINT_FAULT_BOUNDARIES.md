# 2026-12-07 — WAL checkpoint fault boundaries

## Changes

Added explicit, unexported fault-injection seams for the checkpoint sequence:
- snapshot publication;
- active WAL truncation;
- active WAL Sync (reusing the existing Sync seam).

Added regression coverage for the three destructive boundaries:
- a snapshot publication failure leaves the active journal intact and the same WAL instance can retry;
- a truncate failure poisons the instance, while reopening reconciles the already-published snapshot with the still-present WAL;
- a post-truncate Sync failure poisons the instance, while reopening restores the operation history from the snapshot.

Snapshot JSON decoding now rejects trailing JSON values in both the outer envelope and the embedded payload. This closes a parser ambiguity where valid leading JSON could previously be accepted despite additional content.

## Validation status

GitHub Actions continues to create Linux and Windows jobs without assigning runners (runner ID is zero, steps and logs are absent). The latest workflow therefore has no executed Go test, race, formatting, or vet result. These changes are committed but remain unverified by CI.

## Next

- Add a compact snapshot baseline representation only after transition validation can start from a trusted per-operation baseline.
- Add crash/durability tests around snapshot publication and platform-specific directory metadata persistence.
- Investigate GitHub Actions runner provisioning separately; do not interpret jobs with no runner or steps as code test failures.
