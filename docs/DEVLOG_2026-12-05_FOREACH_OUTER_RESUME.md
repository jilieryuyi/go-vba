# For Each outer-iteration regression coverage

Date: 2026-12-05

## Change

Strengthened the two existing nested Do precondition recovery tests inside For Each:

- Repeated `Resume` after a second precondition fault.
- Repeated fault followed by `Resume Next`.

Both tests now accumulate the current For Each item into `visited` before entering the nested Do and assert `visited == 3` for the two-item collection [1, 2]. This checks that the outer enumerator actually reaches the second item; checking only the enumerator factory count was insufficient because the factory can be created once even if iteration does not advance correctly.

The existing assertions for handler calls, body counter, enumerator factory count, and stale continuation cleanup remain.

## Validation

Committed to `main`; no local Go test execution was available. GitHub Actions runs inspected in this session fail before job steps start (`runner_id=0`, `steps=0`). Do not interpret this as a test pass or a source-level test failure.

## Next

When a runner is available, run the full interpreter test suite. If the new assertions fail, trace the exact Resume/Resume Next path and repair the continuation lifecycle before broadening the frame refactor.
