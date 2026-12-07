# 2026-12-08 — Procedure-scoped As New lifetime coverage

## Scope

The previous As New ownership change registered lazy object cells with their owning Environment and routed both lazy construction and Set replacement through the owned-value replacement path. This follow-up adds coverage for the two procedure lifetime classes that use that mechanism.

## Regression coverage

- `TestProcedureLocalAsNewIsReleasedWhenActivationEnds` declares a local `Dim child As New ...`, forces lazy creation, and verifies the class instance is removed when the procedure activation closes.
- `TestStaticLocalAsNewIsReleasedWhenContextCloses` declares `Static child As New ...`, forces lazy creation, verifies the object survives the procedure return, and verifies Context teardown releases it.
- `TestFailedClassInitializationReleasesAsNewChild` forces lazy child creation from `Class_Initialize`, then raises an explicit undeclared-variable error and verifies constructor rollback releases both instances.

The tests use an explicit `Set child = child` read/write to force the lazy read while preserving VBA object assignment semantics.

## Validation status

The tests and source changes are committed, but Go tests have not been executed in this session. GitHub Actions continues to fail before runner allocation: both jobs report `runner_id = 0` and contain zero steps, completing in roughly two seconds. This does not establish a Go compile or test failure. Re-enable/restore Actions runner execution and run:

- `go test ./internal/interpreter -run 'Test(ProcedureLocalAsNewIsReleasedWhenActivationEnds|StaticLocalAsNewIsReleasedWhenContextCloses)$'`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
