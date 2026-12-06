# Property Get error-path object ownership

Date: 2026-12-06

## Change

Added `TestPropertyGetErrorReleasesLocallyAcquiredObjectReference` to
`internal/interpreter/property_get_object_return_ownership_test.go`.

The class getter acquires its backing object into a local Object variable and
then raises a VBA runtime error before assigning the getter result. The caller
uses `On Error Resume Next` and continues.

The test checks that:
- the caller resumes after the VBA error;
- the error metadata remains available to the caller;
- the procedure execution frame and call stack are restored;
- the getter's local object reference has been released before control returns;
- the source variable and class field still own their references; and
- closing the evaluation context balances all AddRef/Release operations.

## Coverage audit

The repository already had focused tests for UDTs containing nested object
references and Variant arrays containing object references. A newly-added
standalone array test was therefore removed as duplicate coverage. The existing
tests remain the source of truth for those successful-return paths.

## Verification

Code commit: `3240476e281d7c69b81e4762ff78b81e973a7564`.
Cleanup commit: `a27a769f643176f1d2668c0ae4b0d4a790804aa3`.

GitHub Actions run `47662119441` completed before runner allocation. Both jobs
report `runner_id=0` and `steps=[]`; no Go command or test execution is
evidenced. This is neither a test pass nor a code-level test failure. Validation
remains pending a functioning runner.

## Next

- Test a failing outer getter after a successful inner getter has returned an
  owned object temporary.
- Test getter-result ownership when passed directly to ByRef and indexed
  assignment paths.
- Once CI runners are available, run the focused interpreter tests, full test
  suite, race detector, and vet.
