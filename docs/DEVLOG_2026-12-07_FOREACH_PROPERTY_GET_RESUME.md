# 2026-12-07 — For Each collection Property Get retry

## Change

Added `TestForEachResumeRetriesFailingPropertyGetCollectionExpression` in
`internal/interpreter/foreach_property_get_resume_test.go`.

The collection expression is an object Property Get. Its first invocation
raises a VBA error; the procedure handler captures the error and executes
bare `Resume`. The retry must re-evaluate the complete For Each statement,
invoke the getter a second time, and only then enumerate the returned array.

The assertions cover getter invocation count, all yielded values, handler
metadata, continuation after the loop, and procedure/error-frame cleanup.

No production change was made: this is a focused regression test for the
statement-retry boundary, not evidence of a production defect.

## Verification

The latest GitHub Actions run still failed before recording any job steps
(`steps=[]` for both Linux and Windows jobs). Go compilation and tests have
not been verified by CI for this commit.
