# Development log — default-member ByRef for UDT storage

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberInvocationForwardsUDTFieldAndArrayElementByRefReferences`.

The regression forwards three arguments through a Host default-member invocation:

- `record.Count`: a scalar UDT field;
- `record.Items(0)`: an array element stored in a UDT field;
- the same `record.Items(0)` location a second time.

The Host test double reads and writes each supplied ByRef reference. Assertions verify that all arguments remain live references, duplicate array-element arguments share a stable reference identity, the UDT scalar field is updated, and both aliased array-element writes reach the original storage.

This extends the default-member reference matrix beyond standalone variables, standalone arrays, and object properties to UDT-backed storage without changing the resolver implementation: the existing `resolveLValue` / UDT field-cell / array-element-cell path is exercised end to end.

## Commit

- Regression: `c6ed90a52143029503cad10a904013d46b145e2f`.

## Validation

No workflow run was visible immediately after the commit lookup. No local Go toolchain run was performed. Formatting, compilation, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

1. Confirm the Actions result and retrieve diagnostics if the job metadata exposes them.
2. Add a deeper nested UDT path (for example `invoice.Item.Values(0)`) to verify parent-cell writeback across multiple UDT levels when passed ByRef.
3. Add cleanup coverage when the Host invocation fails after receiving captured UDT references.
4. Resume combined WAL/manifest/receipt recovery once runtime validation is available.
