# SAFEARRAY partial-decode COM Release retry

Date: 2026-12-07

## Scenario

A native SAFEARRAY(VARIANT) decode copies a valid VT_DISPATCH element and then encounters an unsupported VARTYPE in the next element. Rollback must release the interface reference acquired while decoding the first element. The injected first Release attempt panics to model a transient failure.

## Regression

TestAutomationValueFromNativeSafeArrayPartialDecodeRetriesCOMReleaseFailure verifies that cleanupDecodedAutomationValue transfers the failed cleanup obligation to the caller's still-open AutomationResourceScope. Scope.Close retries Release, clears both fetched temporary SAFEARRAY element VARIANTs exactly once each, and remains idempotent on subsequent closure.

The test isolates the decoded wrapper's AddRef/Release lifecycle by injecting the temporary VARIANT clear seam. It does not destroy the source SAFEARRAY: the containing result VARIANT remains its owner.

## Validation

Windows/amd64 test added. The inspected Actions jobs report runner_id=0 and empty steps; do not claim execution until a Windows runner executes the test and publishes logs.
