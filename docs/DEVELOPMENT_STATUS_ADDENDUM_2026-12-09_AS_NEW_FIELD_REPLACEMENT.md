# Development status addendum — As New class-field replacement ownership

Date: 2026-12-09

## Coverage added

Added an interpreter-level regression test for replacing a lazily-created As New class field with a new instance of the declared class.

The test exercises the ownership transition through ordinary VBA statements:

- Read the As New field to materialize its initial child.
- Retain an independent alias to that child.
- Execute Set parent.Child = New ChildClass.
- Verify the field now refers to a distinct live instance.
- Verify replacement releases only the field's reference: the old child remains alive while the independent alias exists.
- Execute Set oldAlias = Nothing and verify the old child's Class_Terminate runs exactly once when its final reference is released.
- Release the parent and verify the replacement child's Class_Terminate also runs exactly once and the class-instance registry is empty.

This distinguishes field ownership from object lifetime: replacing a field must not invalidate aliases held elsewhere, and the replacement must become the field's owned value.

## Validation boundary

The test is committed but has not been executed locally. The latest GitHub Actions run for the previous commit completed with both Go 1.23 jobs marked failed while exposing steps=null and no logs URL. This is not evidence of a source-level test failure or success. The new regression test therefore remains unverified until a functioning runner executes the workflow.
