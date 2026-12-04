# 2026-12-04 — Verify ByVal dynamic-array ReDim isolation

- Extended the ByVal array contract beyond element mutation: resizing a ByVal dynamic-array parameter must not replace the caller's array allocation or bounds.
- Added `TestStandardProcedureByValArrayReDimDoesNotWriteBack`. The callee executes `ReDim values(0 To 1)` and overwrites an element; the caller must retain its original element and upper bound.
- This is a regression-only change. The invocation path creates a separate parameter cell and clones the Variant array; the test protects that behavior for ReDim as well as element assignment.
- Test commit: `ff86874`.
- Local Go tests and formatting remain unverified; GitHub Actions continues to fail before runner allocation.
