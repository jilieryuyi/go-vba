# 2026-12-07 — Resume Next across GoSub, With, and For Each

## Change

Added `TestResumeNextInsideGoSubRestoresWithReceiverAndForEachCursor` in
`internal/interpreter/with_gosub_foreach_resume_next_test.go`.

The test complements the existing retry-path coverage for the same nested
execution shape. The first item faults during an implicit With-member
assignment, the handler changes the divisor and executes `Resume Next`,
and the second item must continue through the same enumerator. The failed
assignment is skipped; the following worker statement and GoSub Return still
execute.

Assertions cover the member value, worker/handler/return counts, single
enumerator acquisition, With-stack cleanup, procedure-frame cleanup, and
Resume/GoSub continuation cleanup.

No production change was made: this is an additional semantic regression
test, not evidence of a runtime defect.

## Verification

GitHub Actions currently reports both Linux and Windows jobs as failed with
empty step lists, before any workflow step is recorded. This is an execution
infrastructure/runner signal, not a Go test failure. Local test execution is
not available through the GitHub connector, so the new case remains
unverified until a runner executes it.
