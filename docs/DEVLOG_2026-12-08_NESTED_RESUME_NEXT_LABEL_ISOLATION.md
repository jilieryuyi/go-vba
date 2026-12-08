# 2026-12-08 — nested Resume Next and Resume label isolation

## Scope

Extend Host-backed ByRef transaction coverage beyond a nested Callee's bare `Resume`. A Callee now exercises both `Resume Next` and `Resume Recovery`, while its Caller has a separately enabled `On Error GoTo` handler.

## Regression coverage

Added `TestHostTransactionNestedCalleeResumeNextAndLabelKeepCallerHandler` with two subtests:

- `ResumeNext`: the Callee skips only its failing unknown-identifier statement and executes the following assignment.
- `ResumeLabel`: the Callee transfers to its named recovery label and executes the recovery assignment.

Both variants then return to the Caller, which continues and handles a distinct `Err.Raise 724`. Assertions verify the Host ByRef mutation is not replayed (value 11), Caller continuation and Err.Number are correct, transaction Commit occurs once without Rollback, and no handler-active state leaks.

## Commit and verification

- Test commit: `7b42117f3cf5714378d17f4b75b8c3710b4cbab2`.
- Test execution and formatting remain unverified; no pass is claimed.
