# Development Log — Counted UTF-16 BSTR Boundary

## Implemented

Added `AutomationBSTR`, a platform-neutral representation of a counted UTF-16 BSTR payload. It intentionally stores code units without requiring a trailing NUL terminator, because BSTR length is explicit and embedded NUL code units are valid data.

Added helpers:

- `NewAutomationBSTR` / `AutomationBSTR.String`
- `AutomationBSTR.Clone` / `AutomationBSTR.Len`
- `AutomationBSTR.ValidateLength`
- `AutomationValueToBSTR` / `BSTRToAutomationValue`
- `VariantToAutomationBSTR` / `AutomationBSTRToVariant`

The length is measured in UTF-16 code units, matching the ULONG character count used by `SysAllocStringLen`, not UTF-8 bytes or Unicode scalar values.

## Tests

Covers embedded NUL preservation, non-BMP characters/surrogate pairs, independent clone storage, empty and nil payloads, VARTYPE validation, malformed payload rejection, and VBA String round trips.

## Native ownership boundary

This codec does not allocate native BSTR memory. The Windows adapter must call `SysAllocStringLen` using the explicit code-unit count, register `SysFreeString` with `AutomationResourceScope`, and copy returned BSTR content using `SysStringLen` before releasing the native allocation. Never use NUL-terminated scanning to determine BSTR length.

## Next

Implement the Windows-only BSTR allocator/reader and native VARIANT storage with explicit resource-scope ownership, then exercise those files in Windows CI.
