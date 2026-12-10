# Development status addendum — 2026-12-11 lease release directory-sync fault injection

## Change

Added a package-private injectable directory-sync boundary to the file-backed recovery lease store. Lease handles retain the store-bound sync function, allowing deterministic fault injection without changing the exported API. The default remains `syncWALSnapshotDirectory`.

Normal lease release now uses that boundary both when the marker is present and after a prior attempt has already unlinked it. The second path is important: a failed directory sync must leave the in-memory lease retryable, and the retry must sync the parent directory before setting `released`.

Added `TestFileMutationBatchRecoveryLeaseReleaseRetriesDirectorySyncFailure`. It injects a first-call directory sync failure after marker unlink, verifies that the marker is absent while Release returned an error, then verifies the second Release retries the sync and succeeds. A third Release confirms idempotence without another sync.

## Commits

- `3eed5bf16392017fdb7ca31733c37078570720e2` — add injectable store-bound directory sync seam.
- `7164412e2136b1a2079804d30505f04be3108227` — add deterministic release failure/retry test.
- `02c250ebeb5949f14bf36bdb8863e66ac84caad3` — route the unlink path through the injected sync boundary.

## Validation

Committed to `main`. CI has not yet provided an executed test result for this batch. Previous runs failed at runner allocation (runner_id 0, zero steps); no successful build or test is claimed.

## Next

Use the same seam to fault-inject verified stale cleanup, and test that a failed cleanup sync remains retryable. Then consider cross-platform durability semantics and whether directory sync is supported or must be reported distinctly on Windows.
