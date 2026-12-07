# 2026-12-07 — stable cleanup order across concurrent retries

## Defect identified

Two RetryCleanup calls can detach different pending batches and execute Release callbacks concurrently. If the earlier-acquired batch fails and restores first, then a later-acquired batch fails and restores afterward, prepending each failed batch makes the final queue reflect completion order rather than acquisition order.

Because RetryCleanup releases the pending slice in reverse, that inversion changes externally observable COM Release order.

## Production fix

Updated `AutomationOwnedReferenceTransaction` with a monotonically increasing cleanup-order sequence:

- Each pending owner receives a stable sequence when it enters cleanup ownership.
- The sequence survives detach/retry cycles.
- `closeOwners` reserves sequence numbers before invoking external Release callbacks, so a reentrant enqueue cannot overtake an older in-flight obligation merely by completing sooner.
- Failed obligations from concurrent passes are merged and sorted by sequence while holding `tx.mu`.
- Successfully released owners have their sequence entries discarded.
- The mutex protects only queue metadata; it is never held across COM Release callbacks, preserving callback reentrancy.

## Regression test

Added `TestAutomationOwnedReferenceConcurrentRetryRestoresAcquisitionOrder` in `internal/runtime/automation_owned_reference_concurrent_retry_order_test.go`.

The test starts a retry for A, queues B while A is blocked in Release, starts a second retry for B, then deliberately lets A restore before B. Both first attempts fail. The next retry must release B before A, proving the queue is restored by acquisition sequence rather than completion order.

Expected callback sequence: `A, B, B, A`.

## Commits

- Production fix: `09113bdb6911dfb6b0693b1979440767c44ca996`
- Reserve sequence before external callbacks: `896287dc05a5918da27d7d37de6af7752ef5bef0`
- Regression test: `4d57b2f6899203812aa266e3c1b0b8798d7873cf`
- Fixture cleanup: `7a29b4bc609d68bfbb2974d2b196970be2f5c4af`

## Verification

No local Go toolchain was executed. Do not claim gofmt, compilation, unit tests, race tests, vet, or Windows native Automation passed until a runner actually executes those steps.

## Next

Audit every path that transfers an AutomationOwnedValue into transaction cleanup ownership. Confirm sequence reservation happens before any external callback and that successful completion releases its sequence metadata. Add coverage for multiple owners from a single closeOwners batch interleaving with reentrant pending additions.
