# 2026-12-07 — Typed Automation exception survives WithEvents

## Change

Added a Windows-independent interpreter regression test, `TestWithEventsAutomationCallbackPreservesTypedAutomationException`, covering the full callback boundary:

1. A class instance binds a metadata-aware Automation source through `WithEvents`.
2. The VBA event procedure receives a ByRef argument and executes successfully.
3. The host reference rejects the synchronous ByRef write-back with a typed `runtime.AutomationExceptionError` wrapped by `NewAutomationExceptionHostError`.
4. The callback returns an error that still exposes the original typed Automation exception through `errors.As`.
5. The owning EvaluationContext exposes the mapped WCode as `Err.Number`, along with Description and Source.

This verifies the previous callback-error recording change does not flatten or replace the native exception cause while updating VBA Err state.

## Commit

- `1a1f3fbdc510fbda02af24e9c6c461e5ed15323f`

## Verification

No Go compiler or test execution is available in this session. The regression is committed but unverified; do not infer a pass from source inspection. Run the focused test and the full Linux/Windows suites on a functioning runner.

## TypeLib metadata audit

The native event TypeLib resolver currently assigns parameter named-argument DISPIDs from the zero-based formal parameter ordinal because FUNCDESC/PARAMDESC does not expose an independent parameter DISPID field in the portable model. The native sink uses those IDs to resolve named arguments. This mapping must be validated against real outgoing dispinterfaces and ITypeInfo::GetIDsOfNames behavior before changing it; do not substitute member DISPIDs or invent IDs from unrelated metadata.
