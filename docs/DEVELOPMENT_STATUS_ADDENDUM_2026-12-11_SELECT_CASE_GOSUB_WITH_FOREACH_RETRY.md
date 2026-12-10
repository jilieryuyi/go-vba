# Development status addendum — Select Case retry across GoSub, With and For Each

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_gosub_with_foreach_retry_test.go`.

This complements the Resume Next integration scenario with the distinct VBA `Resume` retry path:

- A For Each loop retains one enumerator across both iterations.
- The caller enters a With scope before transferring control with GoSub.
- The GoSub worker evaluates a Select Case selector using the current item and a divisor.
- The first selector evaluation faults; the handler repairs the divisor and executes Resume.
- Resume must retry the failed Select Case selector, execute the matching Case body, and return through the original GoSub frame.
- The second iteration must proceed normally and select its own Case branch.

Assertions distinguish retry from skip behavior: both Case bodies run, both worker tails run, the handler runs once, and the With receiver and enumerator are not lost or recreated. The test also checks recovery, handler, and procedure-frame cleanup.

## Commits

- `21c084b36a82129dacd92bf65b1bc1ae9e6f750d` — Resume Next integration scenario.
- `35252db74ec63aaf366dcf78d26f59870136148f` — previous development status addendum.
- `0fdb1066a6ce8751833db79dcb6a7eda2db84cc0` — Resume retry integration scenario.

## Validation

Committed but not locally executed. The latest available test workflow for the preceding integration test failed before exposing any steps or logs (`steps=null`, `logs_url=null`). This is runner-level evidence only and does not establish whether the Go test passed or failed.

## Implementation review

Reviewed the execution-frame Resume dispatch and the With/For Each continuation paths in `internal/interpreter/context.go`. The implementation explicitly snapshots and restores With receiver stacks around loop continuation replay, carries GoSub return frames through the cursor, and keeps the For Each enumerator closure alive. No production-code change is made in this increment because the reviewed paths alone do not establish a reproducible implementation defect. The new paired tests provide a narrower regression boundary for the two distinct Resume modes.

## Next

- Inspect repeated faults during continuation replay, including a second error raised by the retried Select Case expression.
- Verify nested With receiver stacks (not only one With level) survive replay without aliasing mutable UDT/array payloads.
- Restore a functioning CI runner and execute the complete interpreter suite.
