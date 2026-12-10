# Development status addendum — repeated Select Case Resume retry

Date: 2026-12-11

## Change

Added `internal/interpreter/select_case_repeated_resume_retry_test.go`.

The regression exercises a fault in the Select Case selector itself and then faults again when VBA `Resume` retries that same statement:

- The selector evaluates `10 / divisor` while divisor is zero.
- The error handler is entered and deliberately leaves the divisor invalid on its first pass.
- `Resume` must retry the Select Case statement rather than skip it or advance into a Case body.
- The retried selector faults again; because Resume has ended the prior handler activation, the configured handler must be entered a second time.
- The second handler pass repairs the divisor; the selector then evaluates to 5 and exactly one matching Case body executes.

Assertions cover two handler entries, one Case-body execution, no Case Else execution, successful continuation after End Select, and cleanup of handler/continuation/procedure-frame state.

## Commit

- `59401691c904ad1e4e81c39ea024ac2d51b90e43` — repeated Select Case Resume retry regression.

## Validation

The test is committed but has not been executed in this session. The repository's recent Actions attempts have exposed failed jobs without usable step/log data; that infrastructure result is not a source-level test result. Do not report this test or the full suite as passing until Go 1.23 CI produces actual execution output.

## Next

- Run this focused test and the complete interpreter package on a functioning runner.
- Extend the repeated-fault scenario through GoSub and nested With/For Each continuation replay.
- Audit whether a second fault during continuation replay preserves the original error source location and Err state without retaining stale retry cursors.
