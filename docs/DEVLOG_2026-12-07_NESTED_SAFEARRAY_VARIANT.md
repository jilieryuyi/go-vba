# Recursive SAFEARRAY(VARIANT) elements

Date: 2026-12-07

## Change

`BuildNativeAutomationSafeArray` now accepts a nested `VT_ARRAY | VT_VARIANT` as an element of an outer `SAFEARRAY(VARIANT)`. It recursively constructs the nested SAFEARRAY, transfers its descriptor into the temporary VARIANT, and relies on `SafeArrayPutElement`'s VARIANT copy semantics before clearing the temporary. This gives the outer array an independent nested-array value while preserving the existing scope-owned rollback behavior.

Two Windows/amd64 regression tests cover:

- Recursive nested-array construction and the expected destruction order: clearing the temporary releases the nested source descriptor, while the outer SAFEARRAY remains scope-owned.
- An outer `SafeArrayPutElement` failure combined with a failed temporary `VariantClear`; the nested descriptor remains reachable until cleanup retry succeeds, and the outer array is destroyed only afterward.

The implementation intentionally supports nested `SAFEARRAY(VARIANT)` values. Other nested SAFEARRAY element VARTYPEs remain rejected rather than being marshalled with ambiguous ownership semantics.

## Verification

Implementation commit: `b281416fb6ff11b5b3397c23e49c07494819bed9`.
Tests: `08638fb8b8063f6a7dcc1db49c7c226e76998fec` and `15d663de2fcefbe7bf731731c4785ae3098b491f`.

These Windows/amd64 tests have been committed but not executed in this environment. No passing test result is claimed.
