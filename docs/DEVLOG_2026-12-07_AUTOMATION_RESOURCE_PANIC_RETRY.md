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

## COM wrapper Close reentrancy and Invoke pinning

Native `IUnknown`, `IDispatch`, and generic interface wrappers now mark a Release attempt as in progress and invoke native `Release` without holding the wrapper mutex. This avoids deadlocking when COM object destruction re-enters Go and calls back into the same wrapper. Pointer access and new operations treat the in-progress wrapper as unavailable.

A re-entrant or concurrent `Close` returns `ErrNativeAutomationReferenceCloseInProgress` rather than claiming cleanup succeeded. This distinction is important: a containing `AutomationResourceScope` sees a failed cleanup and retains its callback for a later retry instead of marking the obligation complete while the outer Release is still running.

`IDispatch.Invoke` now increments an active-call pin, releases the wrapper mutex before entering native COM, and drops the pin afterward. `Close` refuses to release the pointer while an Invoke is active and returns the same retryable in-progress error. This permits callbacks to re-enter the wrapper without releasing the interface beneath an active invocation.

Windows amd64 fixture tests cover re-entrant Close for IUnknown, IDispatch, and generic interfaces, plus the active-Invoke pin rule and retryable concurrent Close behavior.

An additional regression test registers an IDispatch wrapper in an `AutomationResourceScope`, simulates an active Invoke pin, verifies the first scope Close returns the in-progress error and retains the callback, then drops the pin and confirms a second scope Close releases the interface exactly once. The Invoke pin is decremented with `defer`, so a panic in host-side Invoke processing cannot permanently block wrapper cleanup.

## QueryInterface and AddRef callback pinning

Extended the wrapper lifecycle pin to every native `QueryInterface` and `AddRefPointer` path for IUnknown, IDispatch, and generic interface references. Each operation now captures the pointer and increments `activeCalls` under the wrapper mutex, releases the mutex before entering COM, and decrements the pin with `defer`. `Close` returns `ErrNativeAutomationReferenceCloseInProgress` while any such operation is active, allowing the owning resource scope to retry without releasing a pointer used by native code.

QueryInterface wrappers adopt the actual returned interface pointer, not the source pointer. This matters for COM objects that return a distinct interface view or tear-off interface.

Added Windows fixture coverage for re-entrant Close from QueryInterface and AddRef callbacks across IUnknown, IDispatch, and generic interface wrappers. The tests verify that the source remains alive throughout the callback and that returned references are independently released.

## Single-scope ownership registration

Each native COM reference wrapper now accepts at most one successful `Register` operation. Duplicate registration in the same scope and registration into a second scope are rejected, preventing multiple scopes from claiming the same wrapper's single owned reference. A short `registering` reservation is set under the wrapper mutex, then `AutomationResourceScope.Own` is called without holding that mutex because late registration into an already-closed scope may synchronously invoke `Close`.

If late registration cleanup fails (for example, because an active native call pins the pointer), the wrapper records that its cleanup obligation has been assigned. The closed scope retains the failed cleanup resource, and the wrapper rejects registration into another scope. A later `Close` on the original scope retries the same obligation. The wrapper stores only a boolean registration state rather than a scope pointer, avoiding unnecessary scope retention and reference cycles.

Windows fixture tests cover duplicate registration, cross-scope registration rejection for IUnknown, IDispatch, and generic interface references, plus failed late registration and successful cleanup retry.

A concurrent-registration regression test also starts two scope registrations against the same IDispatch wrapper and verifies that exactly one scope can acquire the cleanup obligation; the winning scope releases the interface once.

## Close versus Register reservation

Closed the remaining race between `Register` and `Close`. A wrapper reserves registration before calling `AutomationResourceScope.Own`; during that interval, `Close` now returns `ErrNativeAutomationReferenceRegistrationInProgress` rather than releasing the pointer before its scope cleanup callback has been attached. This also makes registration into an already-closed scope retryable: its synchronous cleanup attempt is retained by the scope and can succeed after the registration reservation is cleared.

Added a deterministic Windows fixture regression test by holding the scope mutex while registration reserves the wrapper. It verifies that a concurrent `Close` is rejected, the COM reference remains alive until registration completes, and the scope subsequently releases it exactly once.
