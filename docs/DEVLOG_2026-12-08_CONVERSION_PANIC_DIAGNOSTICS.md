# 2026-12-08 — Safe formatting for conversion panic payloads

## Finding

`AutomationValueConversionPanicError.Error` formatted the recovered panic payload with `%v`. A panic payload may implement `fmt.Stringer`; its `String` method can itself panic while the runtime is reporting the original conversion panic. That creates a second panic on the diagnostic path and can escape the error boundary.

## Change

- Reuse the runtime's guarded `describeAutomationPanicValue` helper.
- Add `automation_value_conversion_panic_error_test.go` with a Stringer whose `String()` panics.
- Assert the error message retains the payload type and reports the formatting panic without panicking itself.

## Verification

Fix commit: `da13e9d8`.
Regression commit: `95f189e7`.

The regression has not been executed in this environment. GitHub Actions currently reports failed runs without usable runner step details; no Go test, race, vet, or Windows native Automation result is claimed.
