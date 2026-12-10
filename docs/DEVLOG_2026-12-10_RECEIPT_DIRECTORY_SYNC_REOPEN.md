# Receipt directory-sync failure recovery (2026-12-10)

## Change

Added `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure`.

The test injects a directory-sync error after the immutable no-replace receipt link has been published. It then opens a fresh receipt-store instance against the same journal directory, verifies that the receipt is visible, and submits the identical receipt again.

The existing store implementation recognizes an identical current receipt and calls `syncRoot` instead of creating another journal version. The regression asserts that this retry performs the directory-sync step and succeeds.

## Failure boundary

The test covers the ambiguous outcome where publication succeeded but directory durability confirmation failed. It verifies the recovery behavior at the receipt-journal boundary; it does not simulate power loss or prove filesystem-specific crash durability. The injected sync function is deterministic and the test uses the same filesystem namespace across store instances.

## Validation

No Go test, race-detector, or CI pass is claimed without an actual runner result.
