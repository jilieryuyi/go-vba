# 2026-12-08 — Resource scope cleanup status in detailed Invoke results

## Change

Added `AutomationResourceScope.Status()` as a concurrency-safe snapshot of the scope's cleanup lifecycle. It reports close requested/in progress, active leases, currently owned resources, resources still pending cleanup, completion, and the last close error.

The status method copies the resource list under the scope lock and inspects resource completion after releasing that lock. This avoids introducing a scope-to-resource lock-order inversion with resource detach operations.

`NativeAutomationInvokeResult` now includes a `Resources` snapshot populated by `InvokeNativeAutomationDispatchDetailed`, including when the Invoke operation returns an error. `OwnedResources` is deliberately not called a cleanup failure: the scope belongs to the caller, and its temporary resources remain owned until the caller closes it. `CleanupComplete` becomes true only after close was requested, no close is active, no lease remains, and no resource remains owned/pending.

## Tests

- `TestAutomationResourceScopeStatusTracksOwnershipAndCleanupRetry` covers initial ownership, failed cleanup with retained retry obligation, and successful retry.
- Updated `TestInvokeNativeAutomationDispatchMapsEXCEPINFOAndRawArgumentIndex` to assert that the detailed result exposes the still caller-owned resource scope snapshot.

## Validation

Committed to `main`. Local Go formatting and test execution were not available in this session. Windows/amd64 tests have not been run; no passing result is claimed.
