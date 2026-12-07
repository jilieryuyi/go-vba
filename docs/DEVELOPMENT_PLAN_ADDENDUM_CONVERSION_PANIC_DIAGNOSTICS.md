# Development plan addendum — safe conversion panic diagnostics

## P10-RC-08: Prevent secondary panics while formatting conversion panic payloads

**Status:** fix and regression committed; execution pending.

### Acceptance criteria

- [x] A panic payload implementing `fmt.Stringer` cannot cause `AutomationValueConversionPanicError.Error` to panic.
- [x] Diagnostic output retains the payload type and indicates formatting failure.
- [ ] Focused test passes.
- [ ] Full Go suite, race detector, and vet pass.
- [ ] Windows/amd64 native Automation matrix passes.

Implementation: `internal/runtime/automation_value.go`.
Regression: `internal/runtime/automation_value_conversion_panic_error_test.go`.
