# Retryable VT_DISPATCH ByRef cleanup

Date: 2026-12-07

## Change

Added `TestNativeAutomationByRefCloseRetriesDispatchRelease` to the Windows/amd64 ByRef suite. It injects a one-time IDispatch `Release` failure during `AutomationResourceScope.Close`, verifies that both the native pointer cell and its allocation remain intact, then retries the scope close and verifies that the release is attempted exactly twice and the cell is finally freed.

This specifically protects the COM ownership rule that a failed Release must not erase the only retained pointer needed to discharge the reference later.

## Verification

Committed as a Windows/amd64 regression test. It has not been executed in this environment; no passing test result is claimed.
