# 2026-12-08 — As New argument and copied-reference ownership

## Coverage added

The procedure-scoped As New regression suite now covers how an As New class field behaves when passed to procedures and copied into independent variables.

- `TestAsNewFieldPassedByValDoesNotClearCallerField` verifies that assigning Nothing to a ByVal parameter does not clear or dispose the caller's As New field.
- `TestAsNewFieldPassedByRefCanBeClearedAndRecreated` verifies that assigning Nothing through a ByRef parameter clears the actual As New field, releases its previous object, and allows the next read to instantiate a fresh object.
- `TestAsNewObjectReferencesSurviveIndependentObjectAndVariantCopies` verifies that Object and Variant variables acquire independent object-reference ownership. Clearing the original As New field and then one copy must not dispose the object while another copy still owns a reference; clearing the final copy must dispose it.

These cases exercise the shared environment ownership path together with the procedure argument binder. They are intended to guard against regressions where a ByVal activation accidentally aliases caller storage or a Variant/Object copy fails to acquire its own reference lease.

## Validation status

The source changes and tests are committed. Go tests have not been executed in this session. GitHub Actions has continued to fail before runner allocation on the recent commits: both Linux test and Windows Automation jobs report runner ID 0 and zero executed steps. This is not a test result and does not establish whether the new tests compile.

Run after Actions runner execution is restored:

- `gofmt -w internal/interpreter/procedure_as_new_ownership_test.go`
- `go test ./internal/interpreter -run 'Test(AsNewFieldPassedByValDoesNotClearCallerField|AsNewFieldPassedByRefCanBeClearedAndRecreated|AsNewObjectReferencesSurviveIndependentObjectAndVariantCopies)$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## Array ownership regression

- `TestAsNewObjectStoredInArrayOutlivesItsDeclaringField` stores a lazily instantiated class-field object in a typed dynamic object array, clears the original As New field, and verifies the array keeps the object alive until `Erase` releases the final array reference.
- `TestAsNewObjectStoredInVariantArrayOutlivesItsDeclaringField` repeats the lifetime check with an untyped dynamic array (Variant elements), ensuring the nested object reference remains owned through Variant array storage and is released by `Erase`.

This complements the lower-level array ReDim/Erase reference-balance tests with an end-to-end interpreter scenario connecting As New field reads, typed array element assignment, and dynamic-array teardown.

Go tests remain unexecuted in this session; the new test must be run with the interpreter package and full repository suite when a runner is available.

## Whole-array assignment into a UDT field

- `TestAsNewObjectSurvivesWholeArrayCopyIntoUDTField` stores an As New child in a typed dynamic array, copies the entire array into a UDT array field, then clears the original As New field and erases the source array. The object must remain alive while the UDT field owns its copied array and must be released when that destination field is erased.

This adds an interpreter-level regression for nested ownership across whole-array assignment, rather than testing only individual element writes or low-level Variant cloning.

## ByVal Variant containing a nested As New object

- `TestByValVariantUDTReleasesOnlyItsNestedAsNewReference` places an As New class instance inside a Variant-held UDT, passes that aggregate ByVal, and clears the nested field in the callee. The caller's Variant and the original As New field must continue to own the object independently; clearing each owner must not dispose the object until the final reference is released.

- The test explicitly closes the intermediate value snapshots so its disposal assertions measure the intended variable/field owners rather than test-local copies.
