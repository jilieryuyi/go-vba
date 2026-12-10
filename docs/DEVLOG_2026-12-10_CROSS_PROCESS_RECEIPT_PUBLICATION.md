# Cross-process receipt publication serialization

Date: 2026-12-10

## Change

Added `host_argument_transaction_receipt_publication_multiprocess_test.go` with `TestReceiptPublicationGateSerializesCrossProcessLeaseRelease`.

The test launches an independent Go test process. The child opens the same file-backed recovery lease store, acquires the OS-backed per-operation gate through `PublishReceiptWithActiveRecoveryLease`, and pauses inside the publication callback. The parent then attempts to release the lease. Release must remain blocked until the child is released and the publication callback completes. The parent then verifies that a successor can acquire the operation at the next fencing epoch.

This complements the existing same-process test: the new regression exercises the inter-process lock boundary, rather than relying on the in-memory semaphore alone.

## Scope and limitations

- The test validates the built-in file-backed lease gate on the platform running the Go test.
- Windows native Automation CI must still execute the suite to validate the Windows lock implementation.
- The callback must remain bounded and must not call back into lease Acquire/Release for the same operation, because it executes while the recovery gate is held.
- Custom lease stores still need an atomic receipt-publication implementation; the generic fallback remains a compatibility path and is not a substitute for a shared transactional boundary.

## Validation

No local Go runtime is available in this session. GitHub Actions runs have been failing before runner allocation (runner_id=0, steps=0); no Go test result is available yet.
