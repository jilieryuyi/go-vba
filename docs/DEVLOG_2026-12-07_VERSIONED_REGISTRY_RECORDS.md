# 2026-12-07 — Versioned transaction registry records

## Durable record contract

Added a storage-neutral versioned record envelope and strict JSON codec in `host_argument_transaction_registry_persistence.go`.

- Schema version is explicit (`HostArgumentTransactionRegistryRecordVersion`).
- Every record binds a normalized domain identity to one operation ID, SHA-256 fingerprint, and complete resolution snapshot.
- Validation enforces state/metadata invariants before encoding and after decoding: CommitDecided/Committed require the irreversible decision marker; Aborted requires both audit evidence fields and cannot carry a commit marker; Prepared cannot contain terminal metadata; Unknown cannot carry a result token or partial abort evidence.
- Decoder rejects unsupported versions, unknown fields, malformed JSON, and trailing JSON values.
- The codec uses only the Go standard library and does not select or bundle a storage engine.

## Safety follow-up

During the record-contract review, found that generic CAS still allowed `Prepared -> Aborted` without evidence. Removed that transition as well: every Aborted outcome now requires the evidence-bearing resolver path. This prevents a validly encoded terminal record from being created through the ordinary state API without an audit trail.

## Adapter obligations

A durable adapter must provide atomic reservation/CAS and atomically store the entire record. For Host publication, the adapter must additionally couple the commit decision/publication protocol to its own durable WAL or equivalent; this codec alone does not provide crash safety, locking, fsync guarantees, or exactly-once external effects.

## Verification

Added round-trip tests for Prepared, CommitDecided, Committed, Aborted, and Unknown records, plus invalid metadata, unsupported version, unknown field, malformed JSON, and trailing-value cases. Added a regression test preventing Prepared -> Aborted through generic CAS. No local Go test execution is claimed.
