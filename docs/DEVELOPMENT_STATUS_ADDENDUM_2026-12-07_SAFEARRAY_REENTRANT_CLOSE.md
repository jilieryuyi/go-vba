# Development status — SAFEARRAY reentrancy (2026-12-07)

- [x] Avoid holding the SAFEARRAY mutex while calling SafeArrayDestroy or clearing temporary VARIANTs.
- [x] Pin active native reads so Close cannot destroy the descriptor during SafeArrayGetElement.
- [x] Defer destruction requested by a reentrant COM callback until the final active read releases its pin.
- [x] Reject transfer while the descriptor is active or closing.
- [x] Add Windows/amd64 regressions for reentrant Close during SafeArrayGetElement and SafeArrayDestroy.
- [ ] Run gofmt and Windows/amd64 focused tests.
- [ ] Run the full Windows native Automation suite and race/vet checks where supported.

Production change: `internal/runtime/automation_safearray_windows.go`.
Regression: `internal/runtime/automation_safearray_reentrant_close_windows_test.go`.

No Windows test execution is claimed in this status addendum.
