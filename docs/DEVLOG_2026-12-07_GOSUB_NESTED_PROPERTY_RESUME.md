# 2026-12-07 — GoSub + nested Property Get/Let Resume retry

## Coverage added

Added `internal/interpreter/gosub_nested_property_resume_retry_test.go` with `TestGoSubResumeRetriesNestedPropertyGetLetAssignment`.

The caller procedure enters a GoSub target, evaluates a source object's Property Get, and assigns the result through a sink object's Property Let. The first setter attempt raises a trappable error. The caller-level `On Error GoTo` handler executes bare `Resume`.

The regression asserts that Resume retries the complete assignment statement: the source getter executes again, the setter is entered again, and the second getter result is committed. It also verifies that the suspended GoSub Return address survives the nested accessor error and is consumed exactly once.

Expected observable state:

- caller handler count: 1
- source getter attempts: 2
- sink setter attempts: 2
- sink stored value: 20 (the second getter result)
- GoSub worker tail: 1
- statement after GoSub: 1
- procedure, handler, Resume continuation, and GoSub frame state: fully restored/empty

## Verification

Commit: `a8119320`. No Actions run was returned for this commit at the time of this update. The regression is committed but not yet executed by a Go runner. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows native Automation passed.


## Additional coverage: For Each ByRef writeback inside GoSub

Added internal/interpreter/gosub_foreach_writeback_resume_test.go with TestResumeRetriesForEachWritebackInsideGoSub (commit 7e9d7b72).

The GoSub target owns a For Each loop whose Host-backed control variable rejects its first writeback. The procedure-level handler performs bare Resume. Assertions verify that the same yielded value is retried, the loop then consumes the remaining element, and the suspended GoSub Return address is neither lost nor consumed twice.

Expected state: write attempts [2, 2, 3], worker visits 2, worker total 5, worker tail 1, handler count 1, post-GoSub count 1, and no residual procedure/Resume/GoSub frames.

This is committed regression coverage only; no successful Go runner or formatting result is available yet.
