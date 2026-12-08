# 2026-12-08 — Parenthesized temporary boundary in nested Property Set

## Change

Added `TestPropertySetNestedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext` to `internal/interpreter/property_let_set_resume_next_byref_integration_test.go`.

The first indexed Property Set actual is parenthesized, forcing a temporary ByRef slot; the second actual is the unparenthesized caller variable and remains a true ByRef alias. Both are forwarded through an additional procedure frame. The inner procedure increments both formal parameters and raises error 785; caller Resume Next captures the error and continues.

Expected caller value is 115: the temporary's increment must not write back, while the genuine ByRef actual receives +10 and the caller continuation adds +100. This distinguishes the temporary/reference boundary from the duplicate-alias case. Assertions also cover Err metadata, frame restoration, and handler-state cleanup.

## Commit

- Regression: `ba555a57255f2ba0343648a2ea339fc8bc47c8aa`

## Validation

No local Go execution was performed. GitHub Actions runner allocation remains unavailable in recent runs (runner_id 0, zero steps). This test is committed but unverified; no formatting, compilation, focused/full test, race, vet, or Windows Automation success is claimed.

## Next

Add the complementary Property Let parenthesized/named-reordered error-path case only if it exercises a distinct binding path; otherwise prioritize runner-backed validation and any failures it reveals.
