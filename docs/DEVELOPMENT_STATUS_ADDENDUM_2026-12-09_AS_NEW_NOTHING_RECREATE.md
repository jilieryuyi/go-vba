# Development status addendum — As New Nothing and lazy recreation

Date: 2026-12-09

## Coverage added

Added an interpreter-level lifecycle regression test for clearing an As New class field through ordinary VBA syntax and reading it again.

The test covers the full transition:

1. Read the field and materialize its first child instance.
2. Execute `Set parent.Child = Nothing`.
3. Verify the previous child is disposed and its `Class_Terminate` callback runs exactly once.
4. Read `parent.Child` again and verify the As New field lazily creates a distinct, live instance.
5. Verify the recreated instance remains owned by the parent and is disposed exactly once when the parent is released.
6. Verify the class-instance registry returns to empty.

Unlike the earlier direct Environment assignment coverage, this exercises the public VBA expression and assignment paths together, including the caller-owned expression-result references.

## Validation boundary

The regression test was committed to the main branch and read-back verification is pending. GitHub Actions in the latest observed runs reported failed jobs with no step records or log URLs; those results do not establish whether Go compilation or tests ran. No successful test execution is claimed.
