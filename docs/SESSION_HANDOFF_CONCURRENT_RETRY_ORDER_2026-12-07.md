# GoVBA session handoff — 2026-12-07

## Project constraints

- Repository: `jilieryuyi/go-vba`.
- Implement the VBA language runtime and interpreter in Go, targeting deep Microsoft Office VBA compatibility.
- Do not rebuild the user's existing Go Office kernel. Office integration belongs in a later adapter layer.
- Prefer substantial production work with regression coverage, and record durable context in the repository.

## Latest change

Fixed transaction cleanup queue ordering when concurrent RetryCleanup calls detach different batches and their Release callbacks fail in a different order from acquisition.

Production implementation in `internal/runtime/automation_owned_reference.go`:
- Added stable per-owner cleanup sequence numbers.
- Preserve sequence numbers across detach/retry.
- Reserve sequence numbers before external Release callbacks in `closeOwners`.
- Merge pending obligations by acquisition sequence under `tx.mu`.
- Drop sequence metadata after successful cleanup.
- Never hold `tx.mu` across external Release callbacks.

Regression test:
- `internal/runtime/automation_owned_reference_concurrent_retry_order_test.go`
- `TestAutomationOwnedReferenceConcurrentRetryRestoresAcquisitionOrder`
- Forces A to restore before B even though B was acquired later; the next cleanup pass must still release B before A.

Commits:
- Production ordering: `09113bdb6911dfb6b0693b1979440767c44ca996`
- Reserve before callbacks: `896287dc05a5918da27d7d37de6af7752ef5bef0`
- Test: `4d57b2f6899203812aa266e3c1b0b8798d7873cf`
- Test fixture cleanup: `7a29b4bc609d68bfbb2974d2b196970be2f5c4af`
- Devlog: see `docs/DEVLOG_2026-12-07_CONCURRENT_RETRY_ORDER.md`.

## Verification status

No local Go test/race/vet execution has been performed. Check workflow job steps and runner IDs before making verification claims. A workflow failure with runner_id 0 and zero steps is an infrastructure failure, not code/test evidence.

## Next investigation

Audit all transaction-owned cleanup transfer paths:
- `Stage` replacing an earlier staged owner.
- `StageBatch` replacing multiple staged owners.
- `Commit` releasing superseded cell owners plus private snapshots.
- `Rollback` releasing staged values and snapshots.
- `closeRejectedStage` and callback-created pending obligations.

Verify that the cleanup sequence is reserved at the actual ownership-transfer/acquisition point, not merely after a callback returns. Add a multi-owner `closeOwners` interleaving test where one callback enqueues a later obligation while other older owners remain in the same batch. Keep all external callbacks outside transaction locks.
