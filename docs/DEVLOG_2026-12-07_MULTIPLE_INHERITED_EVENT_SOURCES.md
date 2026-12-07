# 2026-12-07 — Multiple and inherited Automation event sources

## Change

Added Windows amd64 TypeLib resolver regression `TestResolveNativeAutomationEventInterfacesResolvesMultipleSourcesAndInheritedMembers`.

The fixture models a CoClass with two outgoing source interfaces. One source is marked default and inherits a base dispatch interface. The test verifies:

- Both source interfaces are returned and their default-source flags remain distinct.
- The derived source exposes its own event plus the inherited base event, preserving the resolver's root-first member order.
- The independent base source remains available as a separate sink contract.
- An optional event parameter with an explicit default survives TypeLib projection, including its zero-based parameter DISPID and converted runtime Variant default value.

This extends the existing single-source LCID/retval projection test and the portable TypeLib inheritance tests. No production code change was required: the existing CoClass source resolver and interface-member inheritance resolver already provide the required behavior.

## Commit

- Regression: `75e9a6cbaba56be9e93d49bbb65504b19326a094`

## Verification

No Go compiler/test command was executed. The Windows-only regression is committed but unverified. Run `go test ./internal/runtime -run 'TestResolveNativeAutomationEventInterfaces'` on Windows amd64, then the full Linux and Windows suites.

## Next

Review the actual outgoing interface metadata produced by the Windows TypeLib importer for dual/dispatch inheritance and default-source flags. Add a fixture that reflects imported FUNCDESC/PARAMDESC optional/default flags, including VT_ERROR/DISP_E_PARAMNOTFOUND defaults, before adjusting any projection behavior.
