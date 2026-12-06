# VARIANTARG partial-build rollback after SAFEARRAY ownership transfer

Date: 2026-12-07

## Regression

Added TestBuildNativeAutomationVariantArgBufferReclaimsTransferredSafeArrayAfterLaterMarshalFailure.

The first argument is a valid VT_ARRAY|VT_VARIANT. It is created, populated, and transferred from the SAFEARRAY resource to the VARIANTARG buffer. The second argument is an invalid Decimal payload ("1/2"), forcing a later-slot marshaling failure.

## Failure injection and expected ownership

The buffer's rollback calls VariantClear on the first slot. Its first call returns E_FAIL, so the SAFEARRAY must not be destroyed and the buffer's cleanup callback must remain retryable in the caller-owned AutomationResourceScope.

The next scope.Close retries VariantClear successfully. The mock VariantClear then destroys the SAFEARRAY once. Further scope.Close calls must not repeat either operation.

Expected counters:
- SafeArrayCreate: 1
- SafeArrayPutElement: 1
- VariantClear: 2 attempts
- SafeArrayDestroy: 1

## Validation

Windows/amd64 test added but not executed in this session. Do not interpret Actions runs without an allocated runner and test steps as test results.
