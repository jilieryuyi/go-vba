# Development Log — Portable Automation VARIANT Boundary Validation

## Implemented

- Added `AutomationValue.Validate()` to validate scalar VARTYPE payload types and reject scalar values carrying SAFEARRAY bounds.
- Validates the supported SAFEARRAY modifier/payload combination, dimensional bounds, and element count before decoding.
- Added a 128-level nesting limit to both VBA Variant → Automation and Automation → VBA conversion paths.
- Kept VT_BYREF rejected by the value-only conversion API. ByRef cannot be safely represented as a copied Variant; it requires a reference-cell adapter with explicit alias identity and writeback semantics.

## Regression coverage

- Wrong scalar payload type and scalar values carrying bounds.
- Empty values with unexpected payloads.
- SAFEARRAY bounds/payload count mismatch and elements without bounds.
- Unsupported typed SAFEARRAY VARTYPE.
- Excessively nested Automation and VBA arrays.

## Validation status

GitHub Actions Run #7747 reports both Go 1.23 jobs as failed, but the API returns no step list and no logs URL. The failure is therefore not attributable to source compilation or tests from available evidence. No successful test run is claimed.

## Next

Design the VT_BYREF reference-cell adapter around stable storage identity, shared alias grouping, and transactional writeback. Preserve the existing Host argument transaction semantics rather than copying values.
