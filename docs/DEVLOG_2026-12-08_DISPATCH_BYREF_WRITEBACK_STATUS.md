# 2026-12-08 — Dispatch ByRef write-back lifecycle status

## Change

Added an explicit lifecycle status to `AutomationDispatchReferenceSet` rather than overloading the common transaction outcome. Dispatch write-back has different semantics: it is a sequence of host `DispatchReference.Write` callbacks with best-effort reverse compensation, not a transactional cell commit.

`AutomationDispatchReferenceSet.Status()` now reports:

- `bound`: caller references have been snapshotted and are awaiting a terminal action
- `written_back`: every final value was written successfully
- `discarded`: the caller selected the no-write-back path (for example, after Invoke failure)
- `write_back_failed`: a write-back stage failed; compensation completion is reported separately

`CompensationComplete` and `PendingCompensations` expose retry obligations without confusing successful restoration with a successful write-back. After `RetryCompensation` succeeds, the outcome remains `write_back_failed` while compensation becomes complete.

## Tests

- `TestAutomationDispatchReferenceSetStatusTracksWriteBackAndCompensation` covers bound, written-back, discarded, failed-with-pending-compensation, and failed-after-successful-retry states.

## Validation

The implementation, tests, and this log were committed to `main`. Local gofmt and Go test execution were not performed in this session. CI remains the verification gate; no passing result is claimed.
