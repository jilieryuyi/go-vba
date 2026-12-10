# Host commit evidence envelope and verification boundary

Date: 2026-12-11

- Added `HostArgumentTransactionCommitEvidence` with explicit outcomes: committed, not_committed, and indeterminate.
- Evidence binds domain identity, operation ID, request fingerprint, immutable manifest mutation digest, and positive recovery fencing epoch. It also carries a Host authority identifier, durable evidence reference, and optional result token.
- Added structural validation and a separate `HostArgumentTransactionCommitEvidenceVerifier` contract. Structural binding is checked before calling the Host verifier. Authority/reference strings are identifiers, not cryptographic proof.
- Indeterminate is explicitly not a retry instruction. The verifier contract is read-only and must authenticate/query authoritative Host evidence.
- Added tests for manifest mismatch, stale epoch, unknown outcomes, and rejection by the Host authority verifier.
- Corrected the operation-registry interface comment: durable registry transitions are not atomic with external Host publication. Host-owned idempotency/fencing/evidence remain a separate boundary.
- Commits: `bab2f93` (evidence model), `0448429` (tests), `e270103` (atomicity boundary documentation).
- Scope limitation: this is the typed evidence envelope and verifier boundary only. It does not yet persist commit evidence in the WAL, resolve Unknown -> Committed, or advance Registry state based on verified evidence.
- Validation: not run in this session; no Go test/race/vet/platform pass is claimed.
