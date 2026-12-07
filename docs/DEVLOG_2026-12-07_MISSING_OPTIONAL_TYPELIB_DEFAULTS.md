# 2026-12-07 — Preserve omitted optional TypeLib defaults

## Finding and fix

The Windows outgoing-event TypeLib projection converted a nil default to VBA Empty. That is correct for a genuinely empty default, but it is not correct for the COM Automation sentinel `VT_ERROR / DISP_E_PARAMNOTFOUND`, which represents an omitted optional argument. The portable `typelib.AutomationValue` model already distinguishes `VariantMissing` and `VariantError`, while the VBA runtime has a distinct `Missing()` sentinel.

Updated `nativeAutomationEventDefault` to accept the portable Automation value representation. `VariantMissing` and `VariantError` carrying `DISP_E_PARAMNOTFOUND` now become VBA `Missing`; ordinary `VariantError` remains a CVErr-style `ErrorValue`. Empty and Null remain distinct. Common scalar Automation values are converted with range checks, and unsupported compound/default kinds fail explicitly instead of silently degrading.

## Regression coverage

- Added a focused Windows test for explicit Missing, COM `DISP_E_PARAMNOTFOUND`, ordinary Automation errors, and Empty.
- Extended the multi-source/inherited event resolver fixture with an optional Variant parameter whose default is the COM missing sentinel. It verifies the sentinel survives TypeLib import/projection as `MissingKind` and retains its own formal parameter DISPID.

## Commits

- Production conversion: `087115bd8eac34cad1d027cd9948996bfd7404af`
- Focused conversion regression: `dbc71d293fca02035196e16631bf343ccb852485`
- End-to-end resolver regression: `f230f18405eced7f86dae38e5ae47323a762fc2b`

## Verification

No Go compiler/test command was executed. The Windows amd64 changes are committed but unverified. Run `go test ./internal/runtime -run 'TestNativeAutomationEventDefault|TestResolveNativeAutomationEventInterfaces'` on Windows amd64, then the full Linux and Windows suites.

## Next

Inspect how the native Windows TypeLib adapter materializes `PARAMDESCEX` and `VARIANT` values into `typelib.AutomationValue`. Verify the `VT_ERROR / DISP_E_PARAMNOTFOUND` representation at that boundary, and cover `FOPT` without `FHASDEFAULT` separately from an explicit Missing default. Keep COM pointer ownership and VARIANT cleanup in the Windows adapter.
