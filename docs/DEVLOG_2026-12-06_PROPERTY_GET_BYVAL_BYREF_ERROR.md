# Property Get ByVal-to-ByRef error-path ownership

Date: 2026-12-06

## Change

Added `TestPropertyGetObjectByValNestedByRefErrorReleasesTemporaries` to
`internal/interpreter/byval_property_get_object_nested_byref_test.go`.

The test passes an object-valued Property Get directly to a ByVal procedure.
That procedure forwards its parameter to a nested ByRef procedure. The nested
procedure clears its ByRef slot and raises a VBA runtime error.

The caller handles the error with `On Error Resume Next`. Assertions verify
caller continuation, Err metadata, restored procedure state, and that the
Property Get result plus both procedure argument slots are released. The
source variable and the property's backing field remain valid owners; context
teardown must balance all AddRef/Release operations.

## Verification

Commit: `dad78138ea855d907cd8145cdcddd3538c264420`.

GitHub Actions run `47662526073` failed before runner allocation. Both jobs
report `runner_id=0` and `steps=[]`; no Go test command ran. This is neither
a test pass nor evidence of a code-level test failure. Local validation
remains pending.

## Next

- Cover indexed assignment consuming a Property Get object result, including
  error unwind after the result has been evaluated.
- Review whether temporary getter leases are released consistently across
  assignment dispatch and failed setter calls.
- Run focused/full/race/vet when CI runner allocation works.

Office-specific document behavior remains outside this runtime work and will
be connected later through the Host Adapter to the existing Go Office kernel.
