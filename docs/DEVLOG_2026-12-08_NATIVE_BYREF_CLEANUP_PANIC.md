# 2026-12-08 — Native ByRef cleanup panic containment

## Implementation

- Wrapped native ByRef VARIANT cell clearing in runNativeAutomationCallback. A panic is converted to NativeAutomationCallbackPanicError rather than escaping cleanup.
- Protected BSTR free, IDispatch/IUnknown Release, and SAFEARRAY destruction in ByRef Close and pure [out] initialization with the same callback boundary.
- Cleanup retains the original pointer until the native release reports success. A recovered panic therefore remains retryable rather than being mistaken for a completed release.
- Added Windows/amd64 regressions for VariantClear panic during Close and SafeArrayDestroy panic during pure [out] initialization.

## Commits

- 67918928bb65b8d50b328085496a686847977e88
- bf2549b67fc286e9fc849d8a4e769ae80dfd377f
- f1777259ac7c63cb99e47ced8c8f92866c7ffbb8

## Validation

Not executed. Windows/amd64 native tests and gofmt remain pending a runner. No test success is claimed.
