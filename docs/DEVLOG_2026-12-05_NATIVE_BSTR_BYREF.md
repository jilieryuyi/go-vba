# 2026-12-05 — Native BSTR pointer ByRef

## Implemented

- Added Windows/amd64 `VT_BSTR | VT_BYREF` support to `NativeAutomationByRefArgument`.
- The native argument contains a pointer to a BSTR pointer cell (`BSTR*`), not an inline string buffer.
- The initial value is allocated as a counted UTF-16 BSTR using the existing `NativeAutomationBSTR` allocator and transferred into the pointer cell.
- After Invoke, the final BSTR pointer is copied using `SysStringLen` semantics, preserving embedded NULs and non-BMP characters, then written to the shared Automation reference cell and original VBA `DispatchReference`.
- Cleanup frees the final BSTR with `SysFreeString`, then frees the pointer cell with `CoTaskMemFree`.
- Added direct replacement and DISPPARAMS integration tests. The unsupported ByRef test now covers VT_DISPATCH, which remains unsupported.

## Ownership contract

For an [in,out] BSTR* call, the COM callee is responsible for releasing the incoming BSTR when replacing it according to the COM Automation ownership contract. The caller-side adapter must not free that old pointer after Invoke because it may already have been released. The adapter owns and frees the final pointer left in the cell. This behavior still needs validation against an actual in-process COM server before production compatibility is claimed.

## Commits

- `025ce88e` — BSTR* ByRef storage and synchronization
- `e26f6eb0` — native pointer replacement test, including embedded NUL and Unicode
- `e9f8b65a` — DISPPARAMS BSTR ByRef integration test
- `84f622d8` — development status update
- `4dd9acb7` — clarify supported native ByRef storage kinds
- `65cac1a7` — record CI runner-allocation evidence

## Validation status

Tests were added but were not executed in this environment. Workflow run `47523306687` failed before runner allocation: both jobs report `runner_id=0`, no runner name, and no steps. This is an Actions infrastructure/runner allocation failure, not a test failure; it also does not prove the code passes.

## Next

1. Implement `VT_DISPATCH | VT_BYREF` with explicit AddRef/Release ownership and integration with `NativeAutomationDispatchReference`.
2. Implement SAFEARRAY pointer replacement.
3. Add a small in-process IDispatch fixture to verify real COM [in,out] behavior and ownership.
