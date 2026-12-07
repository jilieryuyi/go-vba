# 2026-12-08 — SAFEARRAY close ordering and element-call panic safety

## Implementation

- Fixed a cleanup-ordering defect: `finishClose` now returns without calling SafeArrayDestroy when any retained temporary VARIANT cleanup scope fails. The array pointer and ownership remain intact for a later Close retry.
- Wrapped SafeArrayDestroy, SafeArrayPutElement, SafeArrayGetElement, and temporary VariantClear calls with runNativeAutomationCallback.
- SafeArrayGetElement now always releases its active-read pin after a callback panic. If the callback panics after partially writing its output, the zero-initialized VARIANT is cleared best-effort.
- Added tests for deferred parent destruction until temporary cleanup succeeds, and for active-read pin release / partial output cleanup after GetElement panic.

## Validation

Not executed. Latest Actions run 47873090300 failed before runner allocation (runner_id=0, zero steps). No Windows test result is claimed.
