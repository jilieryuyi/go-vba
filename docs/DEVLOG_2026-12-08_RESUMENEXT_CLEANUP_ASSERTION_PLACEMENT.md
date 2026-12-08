# 2026-12-08 — Place Resume Next cleanup isolation assertion on returned-error path

## Review correction

A review of the previous test edit found that the new assertion was inserted into the panic-unwind test because both tests contained the same Context.Close assertion block. The panic test has no returned-error sentinel, so that assertion was vacuous there.

## Change

Moved the assertion into `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError`, where it belongs. The test now verifies that the first independent `EvaluationContext.Close` cleanup error does not satisfy `errors.Is(..., errIndexedByRefFrameReturned)`. The panic test is restored to checking only its panic and cleanup contract.

## Commit

`b9f45a857b136270a4fa7339ce853e9b918088ba`

## Validation

No local Go execution was performed. Latest Actions jobs still fail before runner assignment (`runner_id: 0`, zero steps); this does not establish source correctness or failure. Do not claim gofmt, focused tests, full suite, race, vet, or Windows Automation passed.

## Next

Continue with nested indexed Property Let/Set ByRef cleanup coverage, and prioritize restoring actionable Go 1.23 Linux/Windows CI execution.
