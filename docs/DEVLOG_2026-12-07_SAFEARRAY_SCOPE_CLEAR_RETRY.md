# Durable SAFEARRAY decode ownership and VariantClear retry

Date: 2026-12-07

## Ownership fix

automationValueFromNativeSafeArray now requires a caller-owned AutomationResourceScope for non-NULL SAFEARRAY decoding. It performs descriptor and bounds validation first, then rejects nil scope before reading any element. This avoids creating a local scope whose failed cleanup obligations could become unreachable when the function returns.

A NULL SAFEARRAY remains a valid unallocated empty array. Descriptor errors remain independently observable without requiring a scope.

## Regression coverage

- The partial-decode test now passes a shared scope and explicitly closes it to clear fetched temporary VARIANTs.
- TestAutomationValueFromNativeSafeArrayRequiresScopeBeforeReadingElements verifies nil scope is rejected before SafeArrayGetElement.
- TestAutomationValueFromNativeSafeArrayRetriesTemporaryVariantClearFailure injects a failing HRESULT on the first VariantClear. The first scope.Close reports the failure, the next retries successfully, and another Close does not repeat cleanup.

## Validation

Windows/amd64 tests were updated but not executed in this session. Recent Actions jobs have been created with runner_id=0 and no steps, so they do not constitute test results.
