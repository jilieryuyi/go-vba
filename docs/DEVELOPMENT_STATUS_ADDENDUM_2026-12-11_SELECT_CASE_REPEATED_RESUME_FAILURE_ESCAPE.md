# Development status addendum — repeated Resume failure escape

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_repeated_resume_unrecoverable_test.go`.

The test covers the negative path after a repeated Select Case selector failure:

1. The selector divides by zero and enters the procedure error handler.
2. The first handler activation deliberately leaves the selector invalid and executes `Resume`.
3. The retried Select Case selector fails again and dispatches the handler a second time.
4. The second handler captures `Err.Number`, `Err.Description`, and `Err.Source` before raising a distinct error.
5. The second handler error escapes because the handler is already active.

Assertions distinguish the second selector failure's Err metadata from the final escaping handler error. They also verify no Case branch or post-Select statement executes, handler state does not leak, and procedure/recovery frames unwind.

## Commit

- `de8fe633a9bc220c3da5e81916c6dcb82705cb1d` — repeated Resume failure escape regression.
- `ea582103de3da257f7c7adb469bc62e8f75e188c` — assert the default `Err.Source` value (`GoVBA`) for an interpreter-generated division-by-zero error.

## Validation

Committed to `main`. The test has not been executed in this session. Recent Actions jobs have failed without runner/step information; this is not evidence of a Go compile or assertion failure. Do not report the test as passing until a functioning Go 1.23 runner produces output.

## Next

- Run the focused repeated-Resume tests and the full interpreter package on a functioning runner.
- Verify error source spans and Erl line reporting for the second selector failure.
- Review the production error-dispatch path for the distinction between a nested continuation's original cause and the error raised by an already-active handler.
