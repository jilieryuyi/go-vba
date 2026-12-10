# Durable Host commit evidence store

Date: 2026-12-11

- Added `HostArgumentTransactionCommitEvidenceStore` and a file-backed implementation.
- Evidence is stored as an immutable, checksummed envelope, published using a no-replace hard link, synced before publication completion, and keyed by domain identity + operation ID + recovery fencing epoch.
- Repeated identical publication is idempotent. A different outcome/reference for the same operation and epoch is rejected with `ErrHostArgumentTransactionCommitEvidenceConflict`.
- Loads validate envelope version, strict JSON shape, checksum, operation identity, manifest digest, and requested epoch.
- Added `LoadAndVerifyHostArgumentTransactionCommitEvidence`: a durable checksum is not Host authority proof, so the loaded record must also pass the Host-specific verifier before a caller can rely on it.
- Tests cover reopen persistence, idempotent save, conflicting immutable evidence, wrong-epoch lookup, corruption rejection, and Host verifier rejection.
- Commits: `85d7347` (file store), `a0d3bc0` (store tests), `ed651fe` (verified-load helper), `811edcc` (authority test).
- Important boundary: this store is a separate durable evidence journal; it does not yet atomically append evidence into the Registry WAL or perform a verified Registry transition. It does not authorize replay on `indeterminate`.
- Validation: not run in this session; no gofmt, Go test, race, vet, or platform pass is claimed.
