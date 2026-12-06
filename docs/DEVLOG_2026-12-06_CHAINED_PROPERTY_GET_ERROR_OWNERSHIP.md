# Chained Property Get error-path ownership

Date: 2026-12-06

## Change

Added `TestOuterPropertyGetErrorReleasesInnerGetterTemporary` to
`internal/interpreter/property_get_object_return_ownership_test.go`.

The regression builds two class instances. The inner class stores a host object
and exposes it through Property Get. The outer class stores the inner instance;
its Property Get reads the inner property into a local Object variable and
then raises a VBA runtime error.

The caller uses `On Error Resume Next`. The test verifies that the outer
procedure frame is restored, the caller continues, the runtime error metadata
is preserved, and the inner getter's returned host-object lease is released
during outer-frame cleanup. The host object must remain alive only through the
source variable and inner class field, then reach a balanced AddRef/Release
count after context teardown.

## Verification

Commit: `72981ab0baf18130117ba34f8fda04e910f22157`.

GitHub Actions run `47662356438` completed before runner allocation. Both
Linux and Windows jobs report `runner_id=0` and `steps=[]`; no Go test command
ran. This is not evidence of a test pass or a code-level test failure.
Validation remains pending a functioning runner.

## Next

- Exercise a successful inner getter result passed directly to a ByRef procedure
  parameter, including procedure error unwind.
- Exercise getter results consumed by indexed assignment and verify the
  temporary lease is released on both success and failure.
- Run focused tests, full suite, race detector, and vet when a runner is
  available.

Office-specific document behavior remains outside this runtime work and will
be connected later through the Host Adapter to the existing Go Office kernel.
