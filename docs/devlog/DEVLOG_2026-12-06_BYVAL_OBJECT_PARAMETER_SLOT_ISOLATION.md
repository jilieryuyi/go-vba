# 2026-12-06 — ByVal object parameter reference-slot isolation

## Change

Added `TestByValObjectParameterRebindingDoesNotReplaceCallerReference` in `internal/interpreter/byval_object_parameter_rebinding_test.go`.

The test defines an interface contract and two implementing class modules. A caller variable holds an instance of the original class. A procedure receives that interface variable ByVal and assigns a new implementing object to its local parameter.

Expected behavior: the caller's variable continues to reference the original object. This distinguishes copying an object reference into a ByVal parameter slot from cloning the object itself or aliasing the caller's variable slot.

## Scope and verification

This test covers object parameter slot semantics, adjacent to the UDT value-copy tests. It does not assume that VBA UDTs may contain object-reference fields; that language restriction must be checked against the VBA declaration rules before adding such a UDT test.

No local Go test execution was performed. No production runtime change is claimed.

## Next

- Verify CI and inspect actionable job output.
- Add a complementary case proving that ByVal object parameters retain the same object identity when passed into the callee, even though rebinding the local parameter does not write back.
- Confirm the VBA UDT member-type restrictions from authoritative language documentation before modeling object fields in UDTs.

## Follow-up verification

- Reviewed the existing `TestInterfaceTypedByRefAndByValArgumentsPreserveReferenceSemantics` (introduced in commit `49acf8cb`). Its ByVal `Echo` path already checks that the returned interface value retains the same underlying object identity, so an additional duplicate identity-only test was not added.
- Re-ran failed jobs for workflow run `47571501034`. Both Go 1.23 jobs failed again, but GitHub returned `steps: null` / `logs_url: null`; direct log retrieval returned `BlobNotFound`. The failure cause remains unobservable and cannot be attributed to the new test or runtime.
- No local Go test execution was performed. Verification remains unresolved.
