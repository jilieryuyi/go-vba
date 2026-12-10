# Host Close reentrant cleanup finalization

## Problem

The transaction adapter already retried cleanup queues before invoking the underlying Host transaction's `Close`. A final queue check prevented a Release callback from registering new work during those retry passes and then allowing Host teardown to proceed.

That check did not cover the Host `Close` callback itself. A Host implementation may release native resources during Close, and those releases can re-enter adapter-owned cleanup registration. The old implementation would then mark the adapter closed even though a new cleanup obligation had arrived after the pre-Close check. Because subsequent adapter Close calls were idempotent, that obligation could become unreachable.

## Change

- Track `hostCloseComplete` separately from adapter `closed`.
- After a successful underlying Host Close, inspect both pending cleanup queues while holding the adapter lifecycle mutex.
- If the Host callback registered cleanup, return a retryable barrier error and leave the adapter not-closed.
- A later Close drains the new cleanup and does not invoke the already-successful underlying Host Close a second time.
- Keep the existing behavior when the underlying Host Close itself fails: it remains retryable and may be called again.

## Regression

`TestPublicHostTransactionAdapterRetriesCleanupRegisteredByHostClose` makes the underlying Host Close retain a real native object-reference lease and register its owned Variant for cleanup. It verifies the first Close reports the barrier while the lease remains outstanding, the second Close releases that lease without repeating Host Close, and a third Close is idempotent. The regression asserts exactly one Retain and one successful Release. A second regression injects a one-time Release failure after Host Close has completed: the next adapter Close must preserve the pending cleanup, and a subsequent Close must release it without invoking Host Close again. A third regression makes the Host Close callback panic once and verifies the adapter does not mark Host Close complete, then retries the callback successfully on the next Close. A fourth end-to-end regression forces `StageArray` snapshot cloning to fail on its second native Retain, then forces rollback Release to fail once; it verifies the adapter adopts the pending cleanup handle, retries it before Host Close, and releases the source leases exactly once.

## Validation

The change and regression are committed to the work branch. They have not been executed locally in this session. The latest Actions attempt still fails before exposing any job steps or logs; this is not actionable source-level test evidence. Do not claim gofmt, focused tests, full tests, race tests, or vet passed until a usable Go runner reports those results. Recent repository Actions runs have frequently failed before exposing job steps or logs; that infrastructure state is not evidence of a source-level test failure.
