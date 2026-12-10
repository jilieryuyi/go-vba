# Atomic fencing requirement for receipt publication

Date: 2026-12-10

## Finding

The epoch-guarded receipt adapter had an atomic publication path for the file-backed recovery lease store, but fell back to separate lease validation, epoch high-water lookup, and receipt Save calls for other lease-store implementations.

That fallback had a time-of-check/time-of-use race: an owner could pass validation, lose its lease to a successor, and still publish a stale receipt before the successor's epoch became visible to the receipt store.

## Change

- Introduced the explicit `HostArgumentTransactionMutationReceiptPublicationGuard` contract.
- Receipt publication now requires the lease store to hold the same cross-process exclusion boundary used by Acquire/Release while validating ownership, checking the epoch high-water mark, and executing the receipt Save callback.
- Removed the preflight-only fallback from the guarded receipt writer.
- Rechecked the high-water epoch inside the guarded publication callback.
- Kept Host-side atomic fencing mandatory; this guard protects receipt metadata and is not a replacement for fencing Host mutations.

## Tests

- Existing epoch guard tests now model the atomic publication contract.
- Added a regression proving that a validator with only a preflight ownership check cannot publish a receipt.
- Existing real file-store takeover integration coverage continues to verify that a predecessor cannot overwrite a successor's epoch-2 receipt.

## Commits

- `283936a` — require atomic fencing for receipt publication.
- `04e4401` — model atomic publication in guard tests.
- `8cba2d3` — reject preflight-only lease validators.

## Compatibility note

Custom recovery lease stores used with epoch-guarded receipts must implement the atomic publication guard. A store that can only answer whether a lease is active is insufficient for safe cross-process publication.
