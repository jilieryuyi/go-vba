# Event ByRef resource cleanup retry — 2026-12-11

Implemented retained cleanup for callback-scoped COM resources acquired while reading native event ByRef arguments.

- nativeEventInvokeCore now enqueues a ByRef reference when closing its retained resource scopes fails, while returning E_FAIL for the Invoke cleanup failure.
- Pending cleanup entries retain both the reference and its owning NativeAutomationSTA. Retry on a different STA leaves the entry queued; resources are never retried against an unrelated apartment.
- Added RetryNativeAutomationEventByRefCleanup(apartment) and wired normal event unsubscription plus NativeAutomationEventSourceCleanupError.RetryCleanup to retry pending leases after Unadvise and before connection-point/sink teardown.
- The retry path is reentrant-safe: callers already executing inside the source STA use the internal on-STA helper rather than nesting STA.Do.
- Added TestNativeAutomationEventByRefCleanupFailureIsRetainedAndRetriedOnSTA, covering injected first-release failure, queue retention, rejection of a retry from another STA, and successful retry on the owning STA.

Implementation commits: 96ff5f2d2b35ed6d7d157f4e83a28460e5933c3c, 143a89c8688bcc7a6d63581ab47f5c1b1a2eb703, 5f9a43176d617c6e86e31f3e3110edce92b12d4e, 8c18ea0fd397d23bc52ff92e562334ead0b73f15, fd3ca59ef2908f9343a35d675eaea044218804b5, 543e2c08788154643d1e905cbef7508a1f90a49f. Regression test and STA isolation: 41cf95fedc0e516a08334b6199483feaa2153500, 32ba916ca0d76809aacbc07be029821735cf71c8, 8a89b68533cee5e82945c5f270b5bb3ef0305882.

Validation remains unverified. Actions run 48706406923 (#22767), associated with the follow-up STA-argument fix, failed both Go 1.23 jobs with steps: null and no logs. Jobs were not assigned actionable steps; this is not a source-level diagnosis. No local Go execution is available. Do not claim gofmt, compilation, tests, race, vet, or Windows native checks passed.

Next: strengthen end-to-end Invoke coverage for a ByRef interface/SAFEARRAY snapshot whose cleanup fails, verify retry happens before STA teardown, then restore actionable CI execution evidence and run the full quality matrix.
