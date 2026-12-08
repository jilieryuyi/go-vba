# Development log — nested default-member ByRef getter failure

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberNestedByRefGetterFailureStopsInvocation` to cover the failure path of the nested indexed ByRef capture added in the preceding runtime change.

The test evaluates `obj(root.Child.Missing.Item(2))`, where the intermediate `Missing` getter fails. It asserts that:

- the receiver-prefix getters that are reached are each evaluated exactly once;
- the original getter error is propagated;
- the Host default member is never invoked and receives no arguments;
- the evaluation context and Host-owned result are closed by the test.

This protects the key invariant that ByRef capture must finish successfully before dispatching the callee, and that a failed argument does not trigger a second evaluation or a partial Host invocation.

## Commit

- Regression: `8fea0792d6fa2c32e70fb8edd0077c6335e9d3fa`.

## Validation

No workflow run was visible immediately after the commit query, and no local Go toolchain run was performed. Formatting, compilation, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

1. Check for the Actions run and obtain readable failure details if available.
2. Add a complementary write-failure/cleanup test for a captured reference, ensuring the argument's temporary owned snapshots are released on dispatch failure.
3. Continue ByRef storage coverage for UDT fields and array elements, then return to combined WAL/manifest/receipt recovery.
