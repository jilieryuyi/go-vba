# Development Plan Addendum — Office Dispatch Fixtures

This addendum records completed work that follows the 2026-12-05 Runtime Dispatch metadata fidelity section in `DEVELOPMENT_PLAN.md`.

## Completed

- [x] Add an Office-style method signature fixture with BSTR input, LCID metadata, and an [out, retval] IDispatch result.
- [x] Verify LCID and retval are projected as reserved Missing slots while retaining raw PARAMFLAGS.
- [x] Verify PropertyPut and PropertyPutRef remain distinct in the runtime-neutral dispatch request.
- [x] Verify inconsistent normalized LCID/retval metadata is rejected at the dispatch boundary.

Implementation: `internal/interpreter/office_dispatch_fixture_test.go`.

## Still open

- [x] Exercise the fixture through imported `LibraryDescriptor` / `ImportLibrary` metadata and project the resulting member into a runtime dispatch request.
- [x] Add a platform-neutral DISPPARAMS argument layout helper: named arguments first, positional arguments reversed, and LCID/retval metadata slots omitted.
- [x] Force the PropertyPut/PropertyPutRef value into the first named argument slot paired with DISPID_PROPERTYPUT (-3).
- [x] Add a platform-neutral LCID resolver that supplies the separate IDispatch::Invoke LCID field from a host provider and rejects missing/duplicate providers or slots.
- [x] Assemble a complete platform-neutral Invoke call descriptor containing resolved DISPID, DISPATCH_* flags, separate LCID, and DISPPARAMS.
- [x] Add a portable EXCEPINFO representation and map SCODE / wCode plus source, description, help file, and help context into the existing HostError/HRESULTError chain.
- [x] Add portable Automation VARTYPE conversion for scalar VBA Variants and VT_ARRAY|VT_VARIANT values, preserving array bounds and rejecting unsupported / malformed payloads.
- [x] Add scoped Automation resource ownership with reverse-order cleanup, idempotent release, ownership transfer, and aggregated cleanup errors.
- [x] Add a counted UTF-16 BSTR boundary codec that preserves embedded NULs and validates native length limits.
- [x] Add a Windows-only native BSTR allocator/reader/free wrapper using SysAllocStringLen, SysStringLen, and SysFreeString, with resource-scope registration.
- [x] Add a Windows Go CI job for native Automation tests and vet.
- [ ] Implement the Windows adapter that allocates native VARIANT/BSTR/SAFEARRAY values, forwards Invoke, normalizes retval, and preserves returned object identity.
- [x] Preserve named-vs-positional source argument origin through semantic binding and runtime dispatch projection.
- [x] Mark the PropertyPut/PropertyPutRef assigned-value slot explicitly and expose the reserved DISPID_PROPERTYPUT value (-3) for adapters.
- [x] Reject Missing on required parameters while preserving Optional Missing and reserved LCID/retval slots.
- [x] Reject variadic payloads on non-ParamArray parameters and Missing on ParamArray; represent an empty ParamArray with an empty variadic list.
- [ ] Run focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a functioning Go 1.23 runner. Do not mark verification complete while Actions jobs fail before producing steps/logs.
