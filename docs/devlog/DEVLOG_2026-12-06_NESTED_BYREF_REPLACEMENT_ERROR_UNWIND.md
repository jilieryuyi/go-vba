# Nested ByRef Property Get temporary replacement and error unwind

## Coverage

Added two paired regressions in `internal/interpreter/property_get_object_return_ownership_test.go`:

- `TestIndexedPropertySetGetterTemporaryNestedByRefReplacementNormalReturn` replaces the object-valued Property Get temporary through a nested ByRef helper and returns normally.
- `TestIndexedPropertySetGetterTemporaryNestedByRefReplacementErrorUnwinds` performs the same replacement and then raises a VBA error handled by the caller's `On Error Resume Next`.

Both tests verify that the factory's backing field continues to own the original object, the replacement does not escape the temporary ByRef argument, and both ownership graphs balance after context teardown. The error-path test additionally checks caller continuation, Err metadata, and procedure-frame restoration.

## Commits

- `c3f7f673` — normal nested ByRef replacement.
- `c8304b84` — replacement followed by error unwind.
- This development log and handoff update are recorded separately.

## Verification

The latest Actions jobs observed for the preceding commits ended with `runner_id=0` and `steps=[]`, before any test runner was allocated. No local Go toolchain execution was available. These tests are committed but are not execution-verified; do not report them as passing.

## Next

Extend direct Property Get temporary consumption into assignment targets and nested UDT/array/object graphs. Re-run focused interpreter tests, full tests, race tests, gofmt, and vet when an actual runner is available.
