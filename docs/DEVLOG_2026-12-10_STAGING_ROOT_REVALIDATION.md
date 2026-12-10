# Staging root identity revalidation around I/O

Date: 2026-12-10

## Change

- Revalidate the directory identity immediately after acquiring the staging writer lease. This closes the gap between the initial Save check and lease acquisition.
- Revalidate again after the temporary file has been synced and closed, immediately before atomic no-replace publication.
- Revalidate after reading a staged payload so a directory replacement during the read is not silently accepted.
- Added `TestFileTransactionStagingStoreRevalidatesRootBeforePublish`. The deterministic fault hook renames the opened root after the temp file is synced, creates a replacement directory at the original path, and verifies Save refuses publication into that replacement.

## Commits

- `8e5ff2d084adaab7c11d160795ff6bdf6ccd1b21` — revalidate staging root around durable I/O.
- `b264dab1a1b4eb45377301c1b9680e0a91c0edb1` — add root replacement regression test.

## Validation

The regression test is committed. CI execution is still required; no local Go test, race-detector, or passing CI result is claimed in this change note.

## Remaining boundary

Path-based filesystem operations still cannot provide the same race-free guarantees as operations anchored to an already-open directory handle on every supported platform. The additional checks detect important replacement windows but do not claim to eliminate every possible hostile concurrent rename. A future platform-specific directory-handle implementation should be evaluated before treating the staging store as safe against an actively malicious local filesystem actor.

- Follow-up: the writer-lease release defer is installed before the post-acquisition identity check, so a rejected root replacement still executes lease cleanup. Commit: `b5e7d58414e4ec50927af1162842a59e2d73a926`.

- Added a deterministic `after-load-read` fault boundary and `TestFileTransactionStagingStoreRevalidatesRootAfterLoadRead`. The test replaces the root after bytes have been read and verifies Load refuses to return bytes under a changed root identity. Commits: `3a3e931ff143fea05d8d2f1a9b8f3fcfb90ab73f`, `950f9af542cad445dd1b5bd380bb318078f7a338`.
