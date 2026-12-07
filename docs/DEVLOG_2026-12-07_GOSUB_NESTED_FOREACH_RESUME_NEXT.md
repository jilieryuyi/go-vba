# 2026-12-07 — Resume Next with nested For Each inside GoSub

## Change

Added `TestResumeNextInsideGoSubPreservesNestedForEachEnumerators` in
`internal/interpreter/gosub_nested_foreach_resume_next_test.go`.

The test executes a GoSub worker under two nested host-backed For Each loops.
Each worker visit raises a handled error. The handler executes `Resume Next`,
which must skip only the failing statement and continue to the worker tail and
GoSub Return. The outer enumerator must be acquired once; the inner
enumerator must be acquired once per outer item.

Assertions cover all four worker/handler/return paths, both outer iterations,
enumerator acquisition counts, and cleanup of procedure and recovery frames.

No production change was made because this pass adds a separate regression
case; it does not establish a runtime defect.

## Verification

GitHub Actions jobs for the preceding commits completed as failures with
zero recorded steps and no runner name. The workflow did not reach Go test
execution. This test therefore remains unverified until a runner executes it.
