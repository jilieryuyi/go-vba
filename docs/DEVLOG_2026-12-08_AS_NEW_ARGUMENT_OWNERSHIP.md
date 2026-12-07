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
