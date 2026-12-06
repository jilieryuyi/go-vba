# 2026-12-07 — Compact WAL baseline groundwork

## Implementation

Introduced an explicit checkpoint baseline model:
- a global sequence high-watermark;
- one latest validated registry record per domain/operation key;
- the sequence at which each operation's latest record was observed.

Added `BuildHostArgumentTransactionRegistryWALBaseline`, which accepts only a fully validated contiguous history and reduces it to latest-per-operation state. Baseline records are sorted by domain and operation ID so serialized snapshots are deterministic.

Added `ValidateHostArgumentTransactionRegistryWALTail`, which validates a post-checkpoint suffix from the trusted baseline:
- tail sequence must begin at high-watermark + 1 and remain contiguous;
- previously known operations must preserve fingerprints and obey the existing transition state machine;
- new operations must begin in Prepared;
- malformed, duplicate, or out-of-bound baseline records are rejected;
- sequence overflow is rejected.

Regression tests compare a valid full history with its compact-baseline-plus-tail validation, and reject an illegal Prepared-to-Committed transition and a sequence gap.

## Scope

This is the validation foundation, not yet a new on-disk snapshot format. The active WAL still uses snapshot version 1 and retains full history. The next step is to introduce a versioned compact snapshot with a verifiable checkpoint-prefix digest so a crash between snapshot publication and WAL truncation can be recovered without retaining every historical event in the snapshot.

## Validation

GitHub Actions has repeatedly failed to allocate runners (jobs have no runner ID, steps, or logs). No executed test result is available; these commits must be treated as unverified until CI actually runs.

Additional integrity checks now require:
- every baseline operation's latest sequence to be unique;
- the maximum latest-operation sequence to equal the global high-watermark;
- a non-zero high-watermark to have a represented latest operation.

These constraints reflect the current append-only registry model, which has no operation deletion. Tests cover omitted operation state, duplicate latest sequence, and a non-empty high-watermark with no records.
