# Development plan addendum — Get non-variable target (2026-12-20)

- [x] Add a Binary Get source regression for a non-assignable arithmetic expression target.
- [x] Verify failure occurs before stream consumption and does not mutate the file payload or unregister the handle.
- [x] Keep the test in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [ ] Confirm focused and full test execution through CI; no execution success is inferred from the commit.
- [ ] Continue the MS-VBAL §5.4.5.12 target audit for Object/class declarations and recursively incompatible UDT layouts.

Test commit: `7cab19ca5e80227ff45ef3969825cbe4fddea9af`.
