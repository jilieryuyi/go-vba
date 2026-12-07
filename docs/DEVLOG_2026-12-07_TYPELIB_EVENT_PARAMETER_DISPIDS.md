# 2026-12-07 — TypeLib event parameter DISPIDs and metadata validation

## Confirmed COM rule

Validated the parameter DISPID convention against Microsoft documentation:

- `ITypeInfo::GetIDsOfNames` maps the member name to the member DISPID and each parameter name to a parameter DISPID. Microsoft explicitly defines parameter IDs as zero-based ordinals: first parameter 0, second parameter 1, etc. https://learn.microsoft.com/en-us/windows/win32/api/oaidl/nf-oaidl-itypeinfo-getidsofnames
- The Automation protocol documentation for `ITypeInfo::GetNames` specifies that dispinterface method names omit `[lcid]` and `[retval]` parameters. https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-oaut/78533af1-f186-40f7-8b3d-c65ba9c6ee3c

Therefore the resolver's `DISPID: int32(len(event.Parameters))` is correct: it increments over the actual Invoke-visible parameter list after excluding LCID and retval metadata. No change to the ordinal algorithm was necessary.

## Implementation hardening

Updated `NativeAutomationEventCall.AutomationArguments` to validate the supplied parameter metadata before mapping incoming named DISPIDs. If two formal parameters declare the same DISPID, mapping now fails with an explicit metadata-ambiguity error instead of silently selecting the first matching parameter.

Added `TestNativeAutomationEventCallRejectsDuplicateParameterMetadataDISPIDs` to verify the duplicate is rejected and no partial argument frame is returned.

Added an explanatory comment to `ResolveNativeAutomationEventInterfaces` documenting the zero-based ordinal rule and why excluding LCID/retval before assigning the ordinal is required. Existing `TestResolveNativeAutomationEventInterfacesFromTypeLibrary` already asserts that the visible parameters receive DISPIDs 0 and 1 after LCID and retval are excluded.

## Commits

- Duplicate metadata guard: `52755b248b0211843d556240071661fe3bbc8752`
- Resolver rule documentation: `fd42b6734a9f2dd0e597dbc0ffb0f8827daff264`
- Regression test: `398f3d3e3c58783e7afcebbe6ffa570303cd34ea`

## Verification

No Go compiler or test command was executed. The code and tests are committed but unverified. Run the focused Windows runtime tests (including TypeLib resolver tests) and full Linux/Windows suites on a functioning runner.

## Next

Extend the TypeLib event resolver tests for optional/default parameter holes and inherited source-interface members. Then inspect real-world Office event metadata fixtures to verify source-interface selection and member DISPID inheritance without changing the documented parameter ordinal rule.
