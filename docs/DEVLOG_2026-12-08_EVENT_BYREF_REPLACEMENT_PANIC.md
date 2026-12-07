# 2026-12-08 — COM event ByRef replacement panic safety

## Implementation

- Wrapped previous IDispatch/IUnknown Release during event ByRef replacement in runNativeAutomationCallback. If release fails or panics, the caller pointer remains unchanged and a newly AddRef'd replacement is released through the retry-aware cleanup helper.
- Wrapped SafeArrayDestroy during event SAFEARRAY ByRef replacement. A failed HRESULT or panic closes the staged replacement scope and leaves caller storage untouched.
- Wrapped VariantClear during event VARIANT ByRef replacement. If clearing the old caller value fails or panics, the replacement VARIANT is cleared and the original caller VARIANT is preserved.
- Added a Windows/amd64 regression that injects a VariantClear panic, checks typed error propagation and unchanged caller data, then retries successfully.

## Commits

- 71a02725672b0c769571226c43adce62d5aa8ccf
- 284518e158be12e14e82c3d0da9d0f8dea478d82

## Validation

Not executed. Windows native tests and gofmt remain pending a functioning runner.
