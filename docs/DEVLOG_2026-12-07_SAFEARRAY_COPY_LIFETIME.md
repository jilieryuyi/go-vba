# 2026-12-07 — SAFEARRAY copied interface lifetime

## Scope

Follow-up to the reentrant SAFEARRAY close change. This change verifies the ownership guarantee for a successful element read that copies a COM interface VARIANT while a reentrant Close is pending.

## Regression

Added `internal/runtime/automation_safearray_copy_lifetime_windows_test.go`. It exercises both VT_DISPATCH and VT_UNKNOWN using the same explicit fake-COM reference accounting.

The test uses a minimal fake IDispatch vtable and explicit reference-count accounting:

1. The source SAFEARRAY owns one interface reference.
2. `SafeArrayGetElement` produces an independent VARIANT copy and increments the reference count.
3. Decoding VT_DISPATCH acquires a separate Go-owned `NativeAutomationDispatchReference`.
4. A reentrant Close request during the native copy is deferred until the native read pin is released.
5. SAFEARRAY destruction releases the source array's reference.
6. Clearing the temporary copied VARIANT releases its copy reference.
7. The decoded dispatch wrapper remains valid after source destruction and releases the final reference exactly once when explicitly closed.

This verifies the intended lifetime chain without requiring a live Office installation.

## Commits

- Production lifecycle implementation: `11e5a0335e4467ce76170a43934f83f216fae81c`
- Reentrant Close tests: `5ed0f87f2d4142d33e5afa06b36708cf1b94cbb5`
- Copied interface lifetime regression: `513b5434ac636e53754e7045ac28b8f48c02372c`

## Verification boundary

The test is Windows/amd64 build-tagged. GitHub Actions run `47848282704` failed for both Go 1.23 and Windows native Automation jobs, with no step metadata or logs exposed. No test execution success is claimed. Formatting, compilation, focused tests, full suite, race, and vet remain unverified.

Follow-up test commit: `aca74563b953069de7556b7233893acfddff54d3`.

## Nested SAFEARRAY and deferred-destroy retry regressions

Added `internal/runtime/automation_safearray_nested_lifetime_windows_test.go`. It builds a two-level fake SAFEARRAY graph, decodes the nested VT_ARRAY|VT_VARIANT into Go-owned AutomationValues, closes the decode scope (which clears the temporary outer VARIANT and destroys the original nested SAFEARRAY), then verifies the decoded scalar remains unchanged.

Extended `internal/runtime/automation_safearray_reentrant_close_windows_test.go` with a scope-driven reentrancy case. The resource scope is closed from inside SafeArrayGetElement while a read pin is active. The deferred SafeArrayDestroy then fails once; the test verifies the pointer remains owned and reachable, the failure propagates from ElementWithScope, a later scope Close retries the same pointer successfully, and another Close is idempotent.

Commits:
- Nested SAFEARRAY lifetime test: `5e9677c7e559b844eff94b8704dbc6b537da4bfa`
- Deferred destroy retry test: `59047a8507c35521aa9ccc7619b4ab40202dfd55`
- Explicit deferred destroy failure propagation assertion: `7f543591e1b636645e987a09abf8bd9d8a1ba2aa`

Both tests are Windows/amd64 build-tagged. They have not been executed on a working Windows runner; no test pass is claimed.

## Partial decode rollback and COM Release retry

Added `internal/runtime/automation_safearray_partial_decode_cleanup_windows_test.go`.

The fake SAFEARRAY has two elements: the first is a valid VT_DISPATCH that decodes into an owned Go wrapper; the second has an unsupported VARTYPE and forces the decoder to roll back the first value. The first IUnknown::Release panics deliberately. The test verifies that the decoder preserves the wrapper's outstanding release obligation in the caller's AutomationResourceScope, that Scope.Close retries Release successfully, and that the temporary VARIANT copies are then cleared without leaking or double-releasing the source array's reference.

Test commit: `fad452fd7ca6f29049f6055a67b4de43b7d3d472`.

This is Windows/amd64 source-level regression coverage only; execution remains unverified.
