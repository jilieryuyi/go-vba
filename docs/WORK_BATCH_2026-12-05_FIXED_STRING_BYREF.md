# Development batch — 2026-12-05

## ByRef fixed-length String array element

### Change

Added `internal/interpreter/fixed_string_byref_test.go` with a source-level procedure call:

- Caller passes `values(1)`, an element of `String * 5` array storage.
- Callee declares `ByRef target As String * 5`.
- Callee executes `LSet target = source`.
- The caller reads the original array element and expects the fixed-width value `"abc  "`.

This exercises the real argument binder and l-value proxy rather than manually constructing a ByRef cell. It is intended to verify that fixed-width declaration metadata survives the procedure-frame alias.

### CI observation

The prior run `47537885064` failed immediately: both jobs completed in roughly one second and reported no steps. This looks like runner/job initialization rather than a reported Go test failure, but the available job metadata does not prove the cause. No actionable compiler or test log was returned through the available API.

### Commit

- `b2eef14f5af314e2006336822bfda37ba267b3dc`

### Verification

- No local Go test execution was performed.
- The ByRef regression is added but unverified. In particular, the parser's acceptance of a fixed-length String parameter declaration must be confirmed by CI.

### Next

- Inspect CI job logs or a subsequent run to distinguish runner initialization failure from source/test failure.
- Add ByRef coverage for UDT fields and UDT-array elements once the array-element proxy case is validated.
- Repair any failing declaration or alias metadata path before broadening the feature.
