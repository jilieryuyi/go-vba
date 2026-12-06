# Multiple transferred SAFEARRAY rollback order

Date: 2026-12-07

## Regression

Added `TestBuildNativeAutomationVariantArgBufferClearsTransferredSafeArraysInReverseOrderAndRetriesOnlyFailure`.

The test builds two SAFEARRAY(VARIANT) arguments, transferring both descriptors into separate VARIANTARG buffer slots. A third deliberately invalid Decimal argument forces the buffer's partial-build rollback.

## Ownership and failure injection

The buffer must clear argument slots in reverse order. The first VariantClear (slot 1) returns E_FAIL; cleanup continues and clears slot 0 successfully. The caller-owned AutomationResourceScope retains the buffer cleanup callback.

A subsequent scope.Close retries slot 1 only. Slot 0 must not be cleared or destroyed twice.

Expected SAFEARRAY VariantClear order: slot 1, slot 0, slot 1 retry.

Expected SafeArrayDestroy order: slot 0, slot 1.

## Related coverage

The SAFEARRAY construction tests already cover SafeArrayPutElement failure combined with a temporary element VariantClear failure. They assert that the temporary VARIANT cleanup is retried before the partially populated SAFEARRAY descriptor is destroyed.

## Validation

Windows/amd64 tests were added but not executed in this session. Actions runs without an allocated runner and test steps are not test results.
