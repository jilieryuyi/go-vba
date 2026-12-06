# SAFEARRAY unallocated-array semantics — 2026-12-06

## Contract confirmed

The portable Automation model already distinguishes an unallocated dynamic array from an allocated array:

- An unallocated array has `VT_ARRAY|VT_VARIANT`, an empty `[]AutomationValue` payload, and no bounds.
- An allocated array carries one or more inclusive bounds and a payload whose element count matches those bounds.
- `AutomationValueToVariant` maps the no-bounds form to `UnallocatedArray()`.
- `BuildNativeAutomationSafeArray` maps the no-bounds form to an explicit `NativeAutomationSafeArray` owner whose native pointer is NULL. Transferring it to a VARIANT transfers a NULL SAFEARRAY pointer and closes the wrapper; no native descriptor is destroyed.

Microsoft [MS-OAUT] section 2.2.30.1 specifies that `SAFEARRAYBOUND.cElements` MUST be nonzero. Consequently, an inclusive dimension with `Upper < Lower` must not be used as a zero-element SAFEARRAY encoding. This work does not claim that every in-process OLE Automation API has identical behavior for zero-count creation; it enforces the wire-format contract and preserves the distinct NULL/unallocated representation.

## Tests added

- Portable AutomationValue round-trip test verifies that an unallocated array remains an Array Variant and remains unallocated after conversion.
- Windows/amd64 test verifies that native construction yields a NULL pointer, transfer preserves NULL, and closing the wrapper/scope is safe.
- Windows/amd64 test verifies that a zero-element dimension is rejected by native SAFEARRAY-bound conversion.

## Commits

- `a57a5b52` — portable unallocated-array round-trip regression.
- `a5b51a57` — native NULL SAFEARRAY ownership and zero-count bound regression tests.

## Validation

No local Windows amd64 test run was performed. CI status must be checked on the test commit; do not infer success from a created workflow run without executable job steps and logs.

## Next

- Verify behavior against a real Windows OLE Automation runtime for a VT_ARRAY VARIANT with a NULL SAFEARRAY pointer and for any zero-count API behavior that is actually supported.
- Audit Invoke input/output and ByRef replacement paths to ensure NULL SAFEARRAY is preserved as unallocated rather than converted to an allocated empty array.
- Continue multidimensional bounds and native array ownership tests.
- Office object-model integration remains a future Host Adapter to the user's existing Go Office kernel.
