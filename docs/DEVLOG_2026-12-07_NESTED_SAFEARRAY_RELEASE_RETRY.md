# Nested SAFEARRAY COM Release retry

Date: 2026-12-07

## Change

Strengthened the nested partial-decode regression so the first IUnknown::Release attempt for the inner VT_DISPATCH object panics. The recursive rollback path must preserve the failed cleanup obligation in the caller's shared AutomationResourceScope.

## Expected lifecycle

1. Decode outer element 0 as an inner SAFEARRAY(VARIANT).
2. Decode its VT_DISPATCH element and acquire one COM reference.
3. Fail decoding outer element 1 due to unsupported VARTYPE.
4. Recursive rollback attempts COM Release and receives an injected panic.
5. scope.Close retries Release successfully, then clears the three fetched temporary VARIANTs.
6. A second scope.Close does not repeat Release or VariantClear.

The regression asserts one AddRef, two Release attempts, and exactly three temporary VariantClear calls.

## Validation

Windows/amd64 test updated. GitHub Actions has previously reported runner_id=0 and empty step lists; this is infrastructure non-allocation, not a test result. Do not claim the test passed until an actual runner executes it.
