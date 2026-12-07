# 2026-12-07 — WithEvents argument binding failures update Err

## Change

Added the Windows-independent interpreter regression `TestWithEventsAutomationArgumentBindingFailureUpdatesErrWithoutWriteBack`.

The test binds a metadata-aware Automation event source to a VBA class `WithEvents` field. The source declares a ByRef LONG event parameter while the VBA handler expects Long; the source then supplies a non-numeric string. This forces the event procedure argument binding/conversion path to fail before its body can write the parameter.

Assertions cover:

- The event callback returns a binding/conversion error.
- The original host ByRef reference remains unchanged because the handler never successfully entered and no write-back is performed.
- The owning EvaluationContext retains a non-zero `Err.Number` and a non-empty `Err.Description` after the callback returns.

The test complements the existing procedure-body failure and typed Automation write-back failure cases. Together they exercise callback errors at argument binding, procedure execution, and host ByRef write-back boundaries.

## Commits

- Regression test: `1fdb5fe07291f6598307683a86f7af7957dbb002`
- Remove wording-dependent error assertion: `0e3cd3d017fedc91b11041c25dc0aebc78694caf`

## Verification

No Go compiler/test command was executed in this session. The new regression is committed but unverified. Run the focused interpreter Automation event tests and full Linux/Windows suites on a functioning runner.

## Next

Inspect the event callback binder's exact conversion/error-number behavior, then add a focused test for duplicate/unknown named event arguments at the native DISPPARAMS to formal-parameter mapping boundary. Do not infer TypeLib parameter DISPIDs from member ordinals; validate the resolver against real ITypeInfo::GetIDsOfNames metadata before changing its convention.
