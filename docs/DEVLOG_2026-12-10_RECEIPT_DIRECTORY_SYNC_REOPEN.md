# Receipt directory-sync failure recovery (2026-12-10)

## Change

Added `TestFileMutationReceiptStoreReopenResyncsPublishedReceiptAfterDirectorySyncFailure`.

The test injects a directory-sync error after the immutable no-replace receipt link has been published. It then opens a fresh receipt-store instance against the same journal directory, verifies that the receipt is visible, and submits the identical receipt again.

The existing store implementation recognizes an identical current receipt and calls `syncRoot` instead of creating another journal version. The regression asserts that this retry performs the directory-sync step and succeeds.

## Failure boundary

The test covers the ambiguous outcome where publication succeeded but directory durability confirmation failed. It verifies the recovery behavior at the receipt-journal boundary; it does not simulate power loss or prove filesystem-specific crash durability. The injected sync function is deterministic and the test uses the same filesystem namespace across store instances.

## Validation

No Go test, race-detector, or CI pass is claimed without an actual runner result.


## CI status at inspection

The push workflow for commit `a5f4933` was created, but both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` initially completed as failures. GitHub returned `BlobNotFound` when fetching the job logs, so the failure cause could not be diagnosed from logs. A rerun of the failed jobs was successfully requested; the run was queued at the latest status check. No test pass is claimed.

The requested rerun also completed with both jobs failed. The latest job IDs were `149232394571` (Windows native Automation) and `149232395057` (Go 1.23); log retrieval remains unavailable. Treat CI as failed/unexplained, not merely pending.
