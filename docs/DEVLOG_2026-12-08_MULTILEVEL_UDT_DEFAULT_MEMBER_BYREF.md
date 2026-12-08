# Development log — multi-level nested UDT array ByRef

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberInvocationForwardsMultiLevelNestedUDTArrayElementByRef`.

The test forwards the same storage location twice through a Host default-member invocation:

`invoice.Item.Values(0)`

The array is nested in a `LineItem` UDT, itself nested in an `Invoice` UDT. The test checks that both arguments carry live references, their reference identities alias, and both Host writes are reflected in the original deeply nested array element.

This verifies the complete parent-cell chain for a multi-level UDT field followed by an array-element projection, specifically through default-member ByRef argument capture.

## Commit

- Regression: `7c8277f4f21ac1be18dd2a60d83dc3a850a257ec`.

## Validation

The preceding test commit `c6ed90a` produced Actions run #16907, which failed both Go 1.23 jobs. Both job records returned `steps=null` and `logs_url=null`, so no source-level cause can be determined. No local Go toolchain run was performed. The new commit's workflow result is pending lookup; no formatting/build/test/race/vet/Windows success is claimed.

## Next

1. Inspect the new Actions metadata for diagnostics.
2. Add a Host invocation failure test after UDT references have been captured, checking error propagation and cleanup.
3. Continue to combined WAL/manifest/receipt recovery after ByRef lifetime coverage is complete.
