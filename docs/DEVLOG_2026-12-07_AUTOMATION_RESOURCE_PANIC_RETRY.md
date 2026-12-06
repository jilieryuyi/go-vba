# 2026-12-07 — Retry Automation resource cleanup after panic

## Finding

`AutomationResource.Close` previously invoked native cleanup callbacks directly. If a COM Release, SAFEARRAY destroy, or other registered cleanup callback panicked, control escaped before the resource reset its `closing` flag. The cleanup obligation remained attached, but subsequent Close calls returned as if another attempt were still active. This could strand the resource and its containing scope permanently.

## Change

- Route cleanup callbacks through `runAutomationResourceCleanup`.
- Convert an error-valued panic into a wrapped error so `errors.Is` can still discover the original cause.
- Convert non-error panic values into descriptive errors.
- Leave the resource incomplete after a panic so the existing retry path can run the callback again.
- Keep the panic boundary at the individual resource callback; the scope can continue releasing sibling resources and retain only failed leaves.

## Regression coverage

- `TestAutomationResourceRetriesCleanupAfterPanic` verifies the resource exits its in-flight state, preserves the panic cause, retries successfully, and never repeats a successful Release.
- `TestAutomationResourceScopeRetriesPanickingCleanup` verifies a scope retains the panicking leaf and can finish cleanup on a later Close.

## Validation

Implementation and regression tests are committed. GitHub Actions status must be checked separately; no local Go test, race, or vet pass is claimed.

## Scope

This change hardens the platform-neutral Automation cleanup primitive used for COM interface references, VARIANT-owned objects, SAFEARRAY resources, and temporary call resources. It does not claim that a panicking native Release succeeded; it records a retryable failure.
## Follow-up edge cases

Extended coverage for non-error panic payloads and resources registered after their scope has already closed. A late registration whose immediate cleanup panics must remain reachable in the closed scope's pending list; a later `Close` retries only that failed cleanup. This also verifies that the panic wrapper is not limited to `error` panic values.

## Owned ByRef snapshot cleanup follow-up

A second ownership edge case was found in `AutomationOwnedReferenceCell.closeSnapshot`: when adopting a snapshot failed validation, fallback cleanup ran directly. If a nested COM leaf then failed Release, the error was returned but no owner retained the retry obligation.

The cell now stores failed fallback cleanup scopes separately from adopted-value owners. `RetryCleanup` drains both queues, keeps failed scopes reachable, and preserves cleanup work queued reentrantly while callbacks execute. A regression test uses an invalid nested SAFEARRAY snapshot with a transient object Release failure and verifies that retry releases the leaf exactly once after success.

## QueryInterface unexpected-output Release retry

Windows COM QueryInterface is specified to return an interface pointer on success, but defensive handling must also account for a broken implementation that writes a non-NULL output pointer while returning a failure HRESULT. Previously the runtime attempted to Release that pointer and discarded any Release error, losing the cleanup obligation.

The Windows adapter now returns `NativeAutomationQueryInterfaceError` when this defensive Release cannot complete. The error unwraps the original HRESULT/cleanup causes and retains an `AutomationResourceScope`; `RetryCleanup` retries only the unexpected output pointer Release. If the immediate Release succeeds, callers continue to receive the ordinary QueryInterface HRESULT error.

A Windows amd64 fixture regression test injects a failed HRESULT plus a non-NULL pointer whose Release vtable entry is initially unavailable, verifies the pending cleanup remains retryable, restores the Release entry, and confirms the retry discharges the reference exactly once.

## AddRef compensation cleanup follow-up

Both native `IUnknown` and `IDispatch` object-clone paths acquire an independent reference with AddRef before constructing the adopted wrapper. Their defensive adoption-failure branch previously ignored a compensating Release error. Although the current pointer validation makes this branch unusual after a successful AddRef, discarding a failed compensation would still violate the ownership contract under malformed or corrupted native state.

The Windows adapter now centralizes this compensation in `cleanupNativeAutomationReferenceAfterFailure`. If Release fails, `NativeAutomationReferenceCleanupError` preserves the original operation error, exposes it through `Unwrap`, and retains a cleanup scope with `RetryCleanup`. The dispatch and unknown clone paths both use this helper rather than dropping Release errors.

A Windows amd64 fixture test makes the Release vtable entry unavailable, verifies that the compensation error retains the reference, restores the entry, and confirms retry releases exactly once.
