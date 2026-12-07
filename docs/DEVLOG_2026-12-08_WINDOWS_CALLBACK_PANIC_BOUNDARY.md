# 2026-12-08 — Windows native Automation callback panic boundary

## Implementation

- Added NativeAutomationCallbackPanicError and runNativeAutomationCallback as a shared Windows/amd64 boundary.
- The helper uses an explicit completion flag, not a non-nil recovered value, so legacy panic(nil) behavior remains detectable.
- MTA and STA resource scopes now convert callback panics to typed errors and still close their resource scopes. Apartment task panics use the same helper.
- FindConnectionPoint, Advise, and Unadvise native call wrappers preserve typed panic causes.
- Advise keeps a cookie returned before a panic in NativeAutomationAdviseError.Subscription, allowing RetryCleanup to issue Unadvise.
- Added regressions for legacy panicnil behavior, STA scope cleanup, Advise cookie retention, and Unadvise retry after panic.

## Validation

Not yet executed. The repository CI has repeatedly failed before runner allocation (runner_id=0, no job steps). No Windows compile/test or formatting success is claimed.
