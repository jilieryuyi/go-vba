# Nested external indexed Property ByRef forwarding

## Change

Added a parsed-source regression in `internal/interpreter/host_member_test.go` for forwarding `root.Child.Item(...)` as a ByRef argument to a Host default member.

## Invariants

- The nested Host receiver is evaluated once per explicit source occurrence; ByRef capture and later write-back do not repeat receiver evaluation.
- The external indexed Property Get and Property Put use the same evaluated index vector.
- The Host mutation is written back through the captured indexed Property reference.
- The Host default-member result remains independent from the ByRef write-back value.

## Scope

This is regression coverage for existing interpreter/Host reference behavior. It does not add an Office dependency or change the runtime-first architecture.

## Validation

The test has been committed but has not been executed in this environment. Existing recent Actions jobs have failed before runner allocation, with runner_id 0 and no job steps. Run the focused test and full Go 1.23 Linux/Windows suites on functioning runners before marking validation complete.