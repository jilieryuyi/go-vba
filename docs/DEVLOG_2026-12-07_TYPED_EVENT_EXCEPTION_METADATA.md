# 2026-12-07 — Typed COM event exception metadata regression

## Change

Added Windows/amd64 regression `TestNativeAutomationEventExceptionInfoPreservesTypedMetadata`.

The test sends an `AutomationExceptionError` through the event sink's EXCEPINFO exporter and checks preservation of:
- `WCode` and `SCODE` (SCODE takes precedence over the Invoke HRESULT when selecting the native failure code);
- Description, Source, and HelpFile BSTR text;
- HelpContext.

All three allocated BSTRs are released by the test, exercising the caller-side ownership contract.

## Verification

This test is Windows/amd64-only. No Windows runner result is available in this session. Run the focused test and then the complete Windows test suite before treating it as verified.

