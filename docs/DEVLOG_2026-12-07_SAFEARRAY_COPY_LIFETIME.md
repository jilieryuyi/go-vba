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
