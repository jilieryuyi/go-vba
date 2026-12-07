# 2026-12-07 — Reentrant SAFEARRAY cleanup

## Runtime change

`internal/runtime/automation_safearray_windows.go` now avoids holding `closeMu` while executing native operations that may invoke COM code.

- `NativeAutomationSafeArray` tracks active native reads and a closing state.
- `ElementWithScope` pins the descriptor, performs bounds lookup and `SafeArrayGetElement` without holding the Go mutex, then releases the pin.
- A COM callback that re-enters `Close` during a read receives `ErrAutomationResourceCleanupInProgress`; the final reader performs deferred destruction after the copied VARIANT is independent.
- `SafeArrayDestroy` and pending temporary VARIANT cleanup run without `closeMu`. Reentrant/concurrent close attempts cannot destroy the same pointer twice.
- Transfer is rejected while a read is active or destruction is pending.

## Regression coverage

`internal/runtime/automation_safearray_reentrant_close_windows_test.go` covers reentrant Close from the SafeArrayGetElement boundary and from SafeArrayDestroy, including exactly-once destruction and final state.

Runtime commit: `11e5a0335e4467ce76170a43934f83f216fae81c`.
Test commit: `5ed0f87f2d4142d33e5afa06b36708cf1b94cbb5`.

## Verification

These files are Windows/amd64 build-tagged. No Windows Go runner execution is claimed here. The CI result must be checked for actual job steps/logs before reporting validation.
