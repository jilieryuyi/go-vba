# Development status addendum — reference cycle disposal

- [x] Identify recursive disposal when mutually-owned instances release back-references.
- [x] Let the active disposal operation own teardown instead of recursively re-entering it.
- [x] Add a two-instance A↔B ownership-cycle regression.
- [x] Assert both instances are disposed and reference counts reach zero after explicit release.
- [ ] Run gofmt and focused interpreter tests.
- [ ] Run `go test ./...`, race, vet, and Windows/amd64 native Automation validation.
- [ ] Define whether unreferenced cycles should be handled by a future tracing cycle collector or remain explicitly managed.

Implementation: `internal/interpreter/class_runtime.go`.
Test: `internal/interpreter/class_runtime_test.go`, `TestMutuallyOwnedClassInstancesCanDisposeWithoutRecursiveReentry`.

Commits: `05f3b7261ed195d0e78247c1db81a72ea39e665c`, `7c509caab86b90e877880a17805636a96b838185`.

Validation remains pending.
