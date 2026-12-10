# Transaction storage backing-directory identity pinning

Date: 2026-12-11

## Scope

Extended the directory-identity invariant from Recovery Lease to the three other durable Host transaction stores:

- FileHostArgumentTransactionMutationReceiptStore
- FileHostArgumentTransactionMutationBatchManifestStore
- FileHostArgumentTransactionCommitEvidenceStore

Each store captures the backing directory's os.FileInfo identity after creating/resolving its root. Operations compare the current directory with that captured identity using os.SameFile and reject a same-path replacement directory.

Receipt Journal checks identity when deriving journal paths, scanning versions, and syncing the root. Manifest and Commit Evidence check identity during path resolution and before directory sync. This preserves the distinction between a missing record inside the original store and an unavailable/replaced backing store.

## Regression coverage

Added replacement-by-directory tests for all three stores:

- TestFileMutationReceiptStoreRejectsBackingDirectoryReplacedByDirectory
- TestFileMutationBatchManifestStoreRejectsBackingDirectoryReplacedByDirectory
- TestFileCommitEvidenceStoreRejectsBackingDirectoryReplacedByDirectory

Each test removes the original root, creates a new directory at the same pathname, places a sentinel file inside it, and asserts both Load and Save reject the replacement. The sentinel and directory entry set must remain unchanged.

Existing replacement-by-file and removed-directory tests remain in place.

## Commits

Production:
- 8d744a933702c8dbd185024f280e028c91cacddc — Receipt Journal
- dd5616dfa631daed39070cee9133c929592d501d — Commit Evidence
- 0bbb8607b49abeba86d3ce15d625dad58d50d2ed — Mutation Batch Manifest

Tests:
- efae0e4dab51de986e8c01e5907e9a7bb771d37f — Receipt Journal
- 1a3121e0dfda8f7f1e40998f7973bc1018497e83 — Commit Evidence
- c2b6c1e9cc240ab1b2d886b41d74202675617a57 — Mutation Batch Manifest

## Validation

GitHub Actions run 48618146563 (run #22008) completed as failure, but both Linux Go 1.23 and Windows Native Automation jobs report steps: null. Job-log retrieval is unavailable and no artifacts were produced. This is non-diagnostic runner failure; no formatting, compilation, unit-test, race, vet, or platform success is claimed.

## Security boundary

The identity check detects persistent replacement between operations. It does not make pathname-based filesystem operations race-free against a hostile concurrent directory swap between validation and use. The parent directory must remain protected from untrusted writers. A stronger follow-up would use retained directory handles and directory-relative operations on each supported platform.

## Next

- Apply retained-directory-handle / directory-relative operations to Receipt Journal, Manifest, and Commit Evidence where supported.
- Audit all temporary-file cleanup and sync paths for directory replacement races.
- Obtain actionable Linux and Windows CI logs; run gofmt, focused tests, full tests, race tests, and vet.
