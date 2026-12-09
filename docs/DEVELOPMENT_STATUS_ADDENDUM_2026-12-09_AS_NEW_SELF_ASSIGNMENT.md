# Development status addendum — As New field self-assignment

Date: 2026-12-09

## Coverage added

Extended the As New class-field ownership regression suite with a self-assignment case.

The test executes:

    Set replacementParent.Child = replacementParent.Child

It then verifies that assigning the currently stored object back to the same field preserves object identity, leaves the instance live, and does not invoke Class_Terminate. The test continues with replacement by a distinct instance and verifies that the original field reference and the independent alias are released separately.

This guards an important ownership edge: the assignment implementation may temporarily acquire a reference to the right-hand side before replacing the left-hand side, but must not dispose the object when both sides identify the same instance.

## Validation boundary

The test source was committed and read back from the main branch. GitHub Actions for recent commits has marked both Go 1.23 jobs failed without exposing executed steps or logs (steps=null, logs_url=null). No local Go test execution was available in this session; the new regression remains unverified by an actual test runner.
