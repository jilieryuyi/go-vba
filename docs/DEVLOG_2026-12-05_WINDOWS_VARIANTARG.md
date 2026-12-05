# 2026-12-05 — Windows/amd64 native VARIANTARG marshalling

## ABI layout

Added a Windows/amd64-only 24-byte VARIANTARG layout. The union begins at byte offset 8 and is explicitly 8-byte aligned. The Go wrapper keeps mutex/ownership metadata after the ABI structure; it never passes the wrapper header as the native VARIANT.

## Supported native values

- VT_EMPTY and VT_NULL
- VT_ERROR, VT_I2, VT_I4, VT_I8
- VT_UI1
- VT_R4, VT_R8
- VT_CY
- VT_DATE (currently rejects dates before 1899-12-30)
- VT_BOOL using VARIANT_BOOL values 0 and -1
- VT_BSTR, including embedded NUL code units

BSTR ownership transfers from NativeAutomationBSTR into VARIANTARG; VariantClear becomes the sole cleanup owner.

## Contiguous argument buffers

Added NativeAutomationVariantArgBuffer. Its backing slice contains only tightly packed native layouts at a 24-byte stride and is suitable for a future DISPPARAMS.rgvarg pointer. It does not expose a slice of Go wrapper objects, whose stride would include synchronization metadata.

The buffer is registered with AutomationResourceScope before population. A later conversion failure clears all earlier initialized elements. Cleanup proceeds in reverse order and can be retried if VariantClear reports a failure.

## Explicitly unsupported

- VT_BYREF native pointer storage
- SAFEARRAY allocation/marshalling
- VT_DISPATCH / IUnknown AddRef and Release
- VT_DECIMAL
- Native IDispatch::Invoke and EXCEPINFO translation

Unsupported types fail explicitly rather than being represented with an incorrect ABI layout.

## Tests added

Windows/amd64-only tests cover ABI size and union offset, scalar encodings, counted BSTR transfer/clear, contiguous argument stride, partial-build cleanup, and pre-epoch OLE DATE rejection.

## Validation status

Windows compilation and tests have not yet been executed in this environment. No successful build or test run is claimed.

## Next

Assemble native DISPPARAMS from the contiguous argument buffer and named DISPIDs, invoke the IDispatch vtable with correct calling convention, and then add VT_BYREF backing storage, SAFEARRAY and interface-pointer ownership.
