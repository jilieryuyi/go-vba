# Development status addendum — repeated Resume and Err.Erl

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_repeated_resume_erl_test.go`.

The regression test assigns numeric source line 100 to a `Select Case` selector that fails twice:

1. The first selector failure enters the procedure's error handler and records `Err.Erl`.
2. The handler executes `Resume` without repairing the selector.
3. The selector fails again; the second handler activation records `Err.Erl` again.
4. The handler repairs the divisor and resumes the same selector.
5. The matching Case executes exactly once and the procedure completes.

The test asserts that both handler activations observe line 100, not a handler line or an outer continuation line. It also checks that the handler and procedure execution frames are restored after successful recovery.

## Commit

- `6651a48d45d8153e4d2b6e5dde1199b8bc4967cd` — repeated Select Case Resume preserves Err.Erl.

## Validation

The change is committed to `main`. The test has not been executed in this session. Previous GitHub Actions runs reported failed jobs with no step records (`steps=null`), so they do not establish whether compilation or assertions pass.

## Next

- Validate the focused repeated-Resume and Err.Erl tests on a functioning runner.
- Extend source-line propagation coverage to nested loop and procedure boundaries.
- Fix production code only when a reproducible failure demonstrates incorrect runtime behavior.
