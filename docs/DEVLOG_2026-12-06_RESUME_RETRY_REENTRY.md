## 2026-12-06 continuation — repeated failure during Resume retry

- Added `internal/interpreter/resume_retry_reentry_test.go`.
- The regression begins with a division-by-zero fault under `On Error GoTo Handler`. The first handler deliberately executes `Resume` without repairing the divisor, so the exact original statement fails again. The second handler invocation repairs the divisor and executes `Resume` again.
- Assertions require exactly two handler entries, a final quotient of 5, no leaked active-handler flag, and no stale nested/loop continuation state after successful retry.
- This specifically checks that a fault raised while retrying a previously failed statement is treated as a new active error and can re-enter the procedure's handler, rather than being swallowed or leaving the handler permanently active.
- Commit: `512edeb46bebeff04e332a93d24a591561e744c8`.
- Verification: not yet executed. Current GitHub Actions jobs have repeatedly failed before runner allocation (`runner_id=0`, empty step list); no passing test result is claimed.
