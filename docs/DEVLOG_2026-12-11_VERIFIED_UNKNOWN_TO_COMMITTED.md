# Verified Unknown-to-Committed recovery

Date: 2026-12-11

- Extended `HostArgumentTransactionResolution` with persisted Host commit evidence authority, immutable reference, manifest digest, and evidence fencing epoch.
- Registry record validation now requires complete evidence metadata, validates the digest and text fields, and binds evidence epoch to the operation's current recovery epoch. Legacy Committed records without evidence remain readable.
- WAL history validation rejects evidence on non-Committed states and prevents a record containing terminal commit evidence from being followed by another event.
- Added the optional `HostArgumentTransactionCommitEvidenceRegistry` capability and a WAL implementation of `ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence`.
- The Host verifier runs before Registry locks are acquired. The Registry then rechecks Unknown state and exact persisted fencing epoch, and appends Committed + CommitDecisionRecorded + ResultToken + evidence binding in one WAL record.
- Only Outcome=Committed is accepted. NotCommitted and Indeterminate do not resolve Unknown as Committed. Stale epochs and verifier failures leave the Registry unchanged.
- Added close/reopen tests for evidence persistence and tests for stale epoch and Indeterminate rejection.
- Commits: `3566e40`, `b9c788c`, `d70fbdd`, `59e673f`, `7d5d040`, followed by formatting commits `b265223`, `b7cb1a3`, `9132f97`, `35a6ce6`, `b224ba0`, `2951f05`, `dd3b425`.
- Validation: local Go tests/gofmt/race/vet have not been run. The prior Actions run failed almost immediately on both jobs and exposed no readable logs/artifacts; its precise failure cause remains unknown. A new CI run is required after these changes.
