# 2026-12-07 — Pointer-backed Automation defaults and ByRef rejection

## Change

Refactored the Windows TypeLib event-default conversion path so it accepts both value and pointer forms of `typelib.AutomationValue`. This matches the portable TypeLib clone model, which deliberately preserves Automation payloads in either representation.

- A non-nil `*AutomationValue` is validated and converted through the same path as a value payload.
- A nil pointer is rejected instead of silently becoming Empty when metadata declares an explicit default.
- `VT_BYREF` defaults are rejected. A TypeLib parameter default is a stored value, not an invocation-time reference cell; interpreting the referent as an ordinary default would erase the ByRef distinction.
- `AutomationValue.Validate` remains the first validation boundary, including nested `VT_VARIANT` integrity and scalar payload constraints.

Added `TestNativeAutomationEventDefaultAcceptsPointerPayloadAndRejectsByRef` for pointer-backed Missing, nil pointer, and a valid ByRef wrapper.

## Commits

- Refactor: `bd17f38698565a5ebbbe33ad71a576204cdb6599`
- Function boundary correction: `4ed302fd6ca15ed68570685a8e6441b2615013c9`
- Regression: `ea888333763fcf4dc0420cdfbb627953f723afa1`
- Formatting corrections: `cb20757ccb15ab72061e125fdc534a38e63b881b`, `ad1096c86d954763175bcf04d361972d8299f2ce`

## Verification

No Go compiler, gofmt, or test command was run. These are Windows/amd64 build-tagged paths and remain unverified until a functioning Windows runner is available.

## Next

The major missing component remains a native Windows TypeLib reader. Implement it as a separate adapter that owns and balances `ITypeLib` / `ITypeInfo` descriptor lifetimes, extracts `PARAMDESCEX` defaults into `typelib.AutomationValue`, and then hands a host-neutral `LibraryDescriptor` to `ImportLibrary`. Keep COM calls out of the portable `internal/typelib` package.
