# Native Invoke partial ByRef SAFEARRAY cleanup queue — 2026-12-11

Added an integration-level regression that enters the actual native event sink Invoke callback with a VT_ARRAY|VT_VARIANT|VT_BYREF argument. The fake SAFEARRAY yields a valid VT_DISPATCH element first and an unsupported VARTYPE second. The first two Release attempts are injected to fail: once during partial snapshot rollback and once during Invoke's deferred ByRef scope close.

The test asserts:
- Invoke returns E_FAIL when snapshot conversion and cleanup both fail.
- The VBA event handler is not entered and puArgErr identifies the failing argument.
- The unresolved reference is retained in the cleanup queue and tagged with the source STA.
- Retrying on a different STA leaves the entry untouched.
- Retrying on the owning STA releases the retained Dispatch reference, drains the queue, and leaves only the SAFEARRAY/source-owned reference.

Test: TestNativeAutomationEventInvokePartialByRefSafeArrayFailureQueuesOwningSTACleanup
Commit: cf26e555e0a362323abaeb641bf43f4cc0a8fb07.

Validation: Actions run #22782 (48707814927) completed failure for both Go 1.23 jobs, but the Jobs API returned steps=null and no per-job logs URLs. There is no evidence that checkout, compilation, or tests executed. No local Windows Go execution is available. The test is authored but unverified.

Next: exercise this path using a real NativeAutomationSTA and verify cleanup is drained before Unadvise/connection-point/sink teardown; investigate why Actions jobs terminate without step metadata before treating CI as a code signal.
