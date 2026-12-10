# Conflict receipt after irreversible commit decision

Date: 2026-12-11

- Fixed `AuditHostArgumentTransactionMutationBatch`: a Conflict receipt is now reported as Inconsistent not only for Committed operations, but also for CommitDecided and Unknown operations carrying `CommitDecisionRecorded`.
- Previously the first switch branch classified any Conflict batch as ordinary Conflict and only special-cased Committed. That allowed an irreversible CommitDecided + Conflict combination to escape the stronger inconsistency classification.
- Added `TestAuditFlagsConflictReceiptAfterCommitDecision`, which persists a real file-backed Applying -> Conflict receipt and audits it against a Prepared -> CommitDecided registry record.
- The test requires `ErrHostArgumentTransactionMutationBatchInconsistent`, the Inconsistent status, and both conflict/irreversible-decision findings.
- Code commits: `a6c4660` (fix), `c6c9798` (regression test).
- Validation: not run in this session; no gofmt, unit, race, vet, or platform pass is claimed.
