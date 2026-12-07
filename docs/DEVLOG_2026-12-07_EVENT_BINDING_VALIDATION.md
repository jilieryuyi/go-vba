# 2026-12-07 — WithEvents binding and named DISPID validation

## Interpreter callback boundary

Added `TestWithEventsAutomationArgumentBindingFailureUpdatesErrWithoutWriteBack`. A metadata-aware source sends a non-numeric string for a ByRef LONG event argument to a VBA Long handler. The test checks callback failure, unchanged host reference, and populated `Err.Number` / `Err.Description` after the callback returns. This complements existing procedure-body failure and typed Automation ByRef write-back failure coverage.

## Native Automation argument mapping

Added `TestNativeAutomationEventCallRejectsInvalidNamedArgumentDISPIDs` with table cases for an unknown parameter DISPID, a duplicate named parameter, and a mismatch between named-DISPID count and argument count. Each case asserts that the mapper returns an error and no partially mapped argument frame.

Source inspection confirmed the native sink normalizes COM `rgvarg` ordering before calling `AutomationArguments`: named slots remain first and positional slots are copied into formal order by reversing the raw positional suffix. The mapping routine therefore consumes its `Arguments` slice in normalized order; do not reverse it again in the portable mapping layer.

## Commits

- Interpreter binding regression: `1fdb5fe07291f6598307683a86f7af7957dbb002`
- Robustness follow-up: `0e3cd3d017fedc91b11041c25dc0aebc78694caf`
- Native named-DISPID regression: `931e7044a73148cf6f5a9b437aa6647e9ca76b3a`
- Test import correction: `bbfe0d2065cac26223f04d8497bae7688bdb2e67`
- Interpreter devlog: `934e73a637bcfb9f788e57018118b72d9dcd0eb5`
- README index: `ff5c384def1938d8c3d9fb0ff3a029b011acf744`
- Session handoff: `966ea868027cdc0c58855e18a7c6b07b8dbe29e2`

## Verification

No Go compiler or test command was executed. Both new regressions are committed but unverified. Run the interpreter test on Linux and the native named-DISPID test on Windows, followed by full Go and Windows Automation suites.

## Next

Validate TypeLib parameter-name DISPIDs against actual outgoing dispinterfaces and `ITypeInfo::GetIDsOfNames`. Continue the event-binding matrix with positional/named mixtures, optional holes, and duplicate/unknown names, keeping COM memory and apartment-specific code inside the Windows adapter.
