# VARIANTARG buffer ownership publication order

Date: 2026-12-07

## Defect

`BuildNativeAutomationVariantArgBuffer` previously registered `buffer.Clear` before populating the argument slots. `AutomationResourceScope.Own` executes cleanup synchronously when the scope is already closed. That allowed `VariantClear` to mark an empty buffer complete before later marshalling wrote BSTR or interface pointers into it, leaving those resources without a live cleanup obligation.

## Fix

The builder now completes all slot marshalling before registering the buffer cleanup callback. If marshalling fails partway through, it first registers the partially populated buffer and then clears it; a failed clear remains retryable through the scope. If the scope is already closed, `Own` performs the only immediate cleanup attempt and its failure is not followed by a duplicate clear.

## Regression coverage

Added a Windows/amd64 test that builds a BSTR-containing argument buffer against an already-closed scope. It asserts that the synchronous `VariantClear` sees the fully populated `VT_BSTR` slot and a non-NULL BSTR pointer, and that cleanup is not repeated.

## Validation

Windows/amd64 test committed; execution depends on GitHub Actions runner availability.

Additional regression coverage verifies the same closed-scope path for `VT_DISPATCH`: the buffer takes one independent AddRef, the synchronous VariantClear releases exactly that temporary reference, and the caller's original wrapper remains valid until explicitly closed.
