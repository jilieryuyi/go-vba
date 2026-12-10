# Development status addendum — repeated Resume in nested execution scopes

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_repeated_resume_nested_scopes_test.go`.

This extends repeated Select Case selector retry into a combined execution path:

- A single For Each enumerator drives two iterations.
- Each iteration enters two nested With receiver scopes.
- A GoSub worker evaluates a Select Case selector using the current item and a divisor.
- The first selector failure enters the procedure error handler; the handler deliberately leaves the divisor invalid.
- Resume retries the same Select Case selector, which fails again and must re-enter the handler.
- The second handler pass repairs the divisor; retry then selects the appropriate Case for each loop item.
- The worker returns to its original GoSub caller, which must still resolve the correct inner and outer With receivers.

Assertions check both object values, the number of worker and handler executions, Case branch selection, one enumerator acquisition, and cleanup of With, GoSub, handler, continuation, and procedure-frame state.

## Commit

- `8969275b1804e927fd7e1305d37e8fb91a124fb4` — nested-scope repeated Resume regression.

## Validation

Committed to the default branch. This session has not executed Go locally. CI must be checked for actual runner execution and test output; a workflow creation or queued status is not evidence that the test passed.

## Review notes

This increment adds a focused regression boundary rather than changing production recovery code without a reproduced defect. If it fails on a functioning runner, inspect the earliest failing invariant first: repeated handler dispatch, nested With receiver restoration, GoSub return cursor, then loop enumerator lifetime.

## Next

- Run the focused nested-scope regression and all interpreter tests on a functioning Go 1.23 runner.
- Add a negative-path test where the second handler pass cannot repair the selector and the error escapes; assert that no stale GoSub, With, or loop continuation survives.
- Verify Err.Number, Err.Source, and source location across the second failure, not only successful recovery.
