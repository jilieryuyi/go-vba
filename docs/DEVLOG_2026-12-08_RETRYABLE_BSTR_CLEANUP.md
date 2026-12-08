# Development Log — Retryable Native BSTR Cleanup

Date: 2026-12-08

## Change

Centralized Windows native BSTR release behind `nativeSysFreeStringCall`, then changed both standalone `NativeAutomationBSTR.Close` and EXCEPINFO cleanup to relinquish pointer ownership only after the release operation reports success.

A failed standalone BSTR release now leaves its pointer and open state intact, so a later Close can retry. EXCEPINFO cleanup attempts all three BSTR fields independently, clears only successfully released fields, and retains failed pointers for the owning resource-scope cleanup pass.

## Tests

- `TestNativeAutomationBSTRCloseRetainsOwnershipWhenFreeFails`: injects one failure and verifies pointer ownership survives until the successful retry.
- `TestNativeEXCEPINFOCleanupRetainsOnlyFailedBSTRForScopeRetry`: verifies independent field cleanup, preservation of the one failed pointer, scope retry, and final cleanup-complete status.

## Validation

Windows-only tests are committed but have not been executed in this environment. No gofmt, Windows test, full suite, race, vet, or CI pass is claimed.
