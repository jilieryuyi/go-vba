# Nested Property Get re-evaluation on bare Resume

Date: 2026-12-06

## Question

When a caller executes bare `Resume` after an indexed Property Let fails, does the interpreter retry the entire failed assignment statement, including an indexed Property Get used to compute the setter index?

## Regression scenario

- The assignment target index is produced by `inner.Value(indexValue)`.
- Each inner getter activation increments both a class-local attempt counter and the ByRef index argument.
- The outer indexed Property Let fails on its first activation and succeeds on its second.
- The caller's named error handler captures the error and executes bare `Resume`.

## Expected assertions

- Inner Property Get executes twice; outer Property Let executes twice.
- The ByRef index mutation from the first evaluation remains visible and is applied again on retry.
- The successful setter stores the index computed by the second getter evaluation and the original assigned value.
- Caller continuation, final Err metadata, and procedure/handler cleanup are preserved.

## Regression

`TestNestedPropertyGetReevaluatesWhenOuterPropertyLetIsResumed` in `internal/interpreter/nested_property_get_resume_retry_test.go`.

## Verification

The test is committed but has not been executed in this workflow. Treat the assertions as a pending compatibility target, not a confirmed runtime result.
