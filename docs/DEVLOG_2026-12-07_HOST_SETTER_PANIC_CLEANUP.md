# Host setter panic and owned-snapshot cleanup

Date: 2026-12-07

## Change

Added `TestHostSetterPreservesCallbackPanicAndRetriesSnapshotRelease` to `internal/interpreter/host_member_ownership_test.go` (commit `44e9aca4`).

The Host Property Let/Set callback deliberately panics while releasing its independently-owned object snapshot also panics. The regression verifies the ownership boundary:

- the original Host callback panic remains the panic observed by the caller;
- the failed snapshot Release is retained in `EvaluationContext.pendingVariantCleanup`;
- a later `EvaluationContext.Close` retries exactly that outstanding cleanup;
- the retry drains the pending queue and balances the successful Release count.

This complements the existing test for a normal setter return followed by Release panic. It exercises the exceptional callback-unwind path rather than only ordinary error returns.

## Verification

No local Go test or gofmt result is claimed. GitHub Actions has repeatedly failed before allocating runners (runner ID 0, no job steps); a real runner-backed result is still required.
