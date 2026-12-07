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
