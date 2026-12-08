# 2026-12-08 — Separate handled procedure errors from teardown failures

## Finding

A forwarded indexed Property Get ByRef call can fail inside a nested procedure while the caller has `On Error Resume Next` enabled. The interpreter handles that VBA runtime error and continues execution. The l-value proxy may nevertheless retain a separate object snapshot whose Release failed during frame unwind.

These are two distinct outcomes: the procedure error belongs to VBA's error-handler path; the retained snapshot Release failure belongs to the later Go-side `EvaluationContext.Close` retry path.

## Change

Extended `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` to assert that the cleanup error returned by the first `Context.Close` does not wrap the already handled procedure error. Existing assertions continue to cover caller continuation, non-zero `Err.Number`, restored interpreter frames, retained cleanup ownership, and successful retry.

## Verification

- Test commit: `8181d0938ae3d5c71afe010f0b7d2a843d268996`.
- No local Go execution is available in this editing pass.
- The latest observed GitHub Actions jobs failed before runner assignment (`runner_id: 0`, empty job steps). This is not a test failure diagnosis and does not validate the change.
- Do not claim gofmt, focused tests, full suite, race, vet, or Windows native Automation passed.

## Next

Restore actionable Go 1.23 Linux and Windows runner execution. Then continue nested indexed Property Get/Let/Set ByRef cleanup coverage, keeping VBA error propagation and resource teardown as separate observable phases.
