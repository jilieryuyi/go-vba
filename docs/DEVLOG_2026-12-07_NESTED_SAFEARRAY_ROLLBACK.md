# Nested SAFEARRAY partial-decode rollback

Date: 2026-12-07

## Scenario

An outer SAFEARRAY(VARIANT) contains an inner SAFEARRAY(VARIANT). The inner array successfully decodes a VT_DISPATCH object reference. Decoding then resumes in the outer array and fails on its next element due to an unsupported VARTYPE.

## Regression

TestAutomationValueFromNativeSafeArrayNestedPartialDecodeRollsBackReferences asserts that recursive rollback releases the COM reference acquired from the inner array. The three fetched temporary VARIANT values remain registered with the shared AutomationResourceScope and are cleared exactly once when the scope closes. A repeated Close must not release or clear anything again.

This checks nested ownership behavior without transferring ownership of either source SAFEARRAY: the source containing VARIANT remains responsible for its own destruction.

## Validation

Windows/amd64 regression added. Do not claim execution until a Windows runner executes the test and publishes test-step logs.
