# Real STA execution for Invoke ByRef cleanup retry — 2026-12-11

Strengthened TestNativeAutomationEventInvokePartialByRefSafeArrayFailureQueuesOwningSTACleanup to use actual NewNativeAutomationSTA instances instead of a manually allocated STA token.

The test now:
- Runs the native IDispatch::Invoke callback inside the owning STA's Do callback.
- Records the thread/apartment identity for every mocked IDispatch::Release attempt and asserts all three attempts (two injected failures and the successful retry) execute on the owning STA.
- Creates a second real STA and verifies RetryNativeAutomationEventByRefCleanup on that unrelated apartment leaves the queued cleanup untouched.
- Retries on the owning real STA and verifies the queue drains and the COM reference count returns to the source-owned reference.

This remains a Windows/amd64 test and has not yet been executed successfully in CI. The fake SAFEARRAY and fake IDispatch vtable are still deterministic test seams; this is a real STA thread/message-pump integration, not a real Office server or external COM server test.

Implementation/test commit: da99b2b6902fda5f74d4b6d7c55662db1c3d087e.

Next: exercise the full event source subscription lifecycle (Advise/Invoke/Unadvise/connection-point close/sink close) on a real STA, including pending cleanup during teardown.
