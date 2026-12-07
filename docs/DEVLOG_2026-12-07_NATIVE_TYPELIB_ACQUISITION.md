# 2026-12-07 — Native registered TypeLib acquisition

## Scope delivered

Added a Windows/amd64 native OLE Automation entry point:

- `LoadNativeAutomationTypeLibrary` calls `oleaut32!LoadRegTypeLib` using an explicit GUID, major/minor version and LCID.
- `NativeAutomationTypeLibrary.TypeInfoCount` invokes the ITypeLib vtable's `GetTypeInfoCount`.
- `NativeAutomationTypeLibrary.TypeInfo` bounds-checks an index and acquires an independently owned ITypeInfo reference through `GetTypeInfo`.
- Both library and type-info handles expose idempotent `Close` methods that release their COM references.
- Calls on a library handle are serialized against Close, preventing a concurrent release while a vtable call is in progress.
- Added Windows/amd64 tests for GUID formatting and nil/zero-value/closed-handle lifecycle behavior.

## Apartment and ownership contract

The caller must initialize COM and call all methods, including Close, from the apartment/thread that owns the interface pointer. This layer does not initialize COM, perform activation, or silently marshal interface pointers across apartments. Each returned ITypeInfo has its own reference and must be closed independently.

## Deliberate boundary

This is the native acquisition/lifetime foundation, not yet a complete TypeLib importer. It does not currently decode TYPEATTR, FUNCDESC, ELEMDESC, PARAMDESCEX or native default VARIANT payloads. Those are the next layer; do not describe this commit as full ITypeInfo parsing.

## Verification

Windows/amd64 build-tagged tests were added but no Windows runner result is available in this session. Run the focused tests and the full Windows suite on a Windows/amd64 runner.
