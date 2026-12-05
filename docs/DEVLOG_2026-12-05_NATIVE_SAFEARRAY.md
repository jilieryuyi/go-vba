# 2026-12-05 — Native SAFEARRAY(VARIANT) and pre-epoch regression

## Implemented

- Corrected the Windows regression test that still expected pre-1899-12-30 dates to be rejected. It now asserts the documented negative OLE DATE encoding (-1.5 for 1899-12-29 noon) and round-trips it.
- Added a Windows/amd64 SAFEARRAY(VARIANT) owner backed by OleAut32:
  - Creates rank-1 and multidimensional arrays from inclusive VBA bounds.
  - Translates row-major runtime bounds to SAFEARRAYBOUND order.
  - Populates elements with SafeArrayPutElement and copies elements back with SafeArrayGetElement.
  - Copies array bounds and elements into the platform-neutral AutomationValue model.
  - Integrates SAFEARRAY ownership with AutomationResourceScope and supports ownership transfer to VARIANT/VariantClear.
  - Destroys arrays idempotently and reports HRESULT failures.
- Integrated SAFEARRAY(VARIANT) marshalling into native VARIANTARG buffers and decoding of native Invoke results.
- Added tests for SAFEARRAYBOUND ABI size, multidimensional row-major index mapping, invalid inputs, and ownership transfer guards.

## Scope and limitations

- This first native SAFEARRAY implementation intentionally supports `VT_ARRAY | VT_VARIANT`. Typed SAFEARRAY element types, direct native VT_BYREF array cells, and SAFEARRAY interface/record elements remain future work.
- Native API behavior and COM ownership still require execution on Windows/amd64. The new tests are build-tagged accordingly.
- The SAFEARRAY wrapper assumes the caller follows COM apartment rules; it does not marshal across apartments.

## Validation

The earlier Windows workflow runs failed while the downloadable job-log blobs were unavailable. The repository contained a stale test asserting that pre-epoch OLE DATE must fail; that contradictory assertion has now been replaced with a successful encode/decode test. The latest changes are committed to `main`; no successful Windows CI result is claimed until a run completes and its test steps are visible.

## Next

1. Add Windows native VT_BYREF cells for scalar and Variant arguments, including stable alias sharing.
2. Add real Windows integration tests with a local IDispatch test server.
3. Extend SAFEARRAY support to typed element arrays and robust nested-array behavior.
4. Diagnose the CI failure from an accessible run log before expanding the native surface further.
