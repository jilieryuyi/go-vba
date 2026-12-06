# Nested ByRef replacement of an indexed Property Get temporary

## Coverage

Added `TestIndexedPropertySetGetterTemporaryNestedByRefReplacementNormalReturn` in `internal/interpreter/property_get_object_return_ownership_test.go`.

The test passes an object-valued Property Get result as the ByRef value argument to an indexed Property Set. The setter forwards that temporary to a nested helper, which replaces it with a different object and returns normally.

Assertions distinguish the two ownership graphs:
- the original object remains owned by the caller variable and the factory's backing field;
- the replacement object remains owned only by its caller variable after the temporary ByRef argument is unwinds;
- reading the factory property still returns the original object;
- closing the EvaluationContext balances both objects' AddRef/Release counts.

## Verification

Commit: `c3f7f673`.

The test was added through GitHub's file API. No local `gofmt`, focused Go test, full test, race test, or vet run was available in this execution. Check the Actions run for this commit; do not claim the test passed until a runner actually executes it.

## Next

Continue the same ownership boundary with the exceptional path: nested ByRef replacement followed by a VBA error. Verify that the replacement temporary is released, the caller resumes, the factory's original field survives, and a subsequent valid setter invocation does not observe stale argument/frame state. Then add direct assignment/consumption cases for Property Get temporaries and re-run focused/full/race/vet when CI runners are available.
