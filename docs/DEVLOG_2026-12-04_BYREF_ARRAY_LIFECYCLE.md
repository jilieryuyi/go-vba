# 2026-12-04 — ByRef dynamic-array lifecycle write-back

- Added `TestStandardProcedureByRefArrayReDimPreserveAndEraseWriteBack` for a standard-module procedure receiving a dynamic Long array ByRef.
- The test grows the array with `ReDim Preserve`, checks that original and newly added elements plus `UBound` are visible to the caller, then calls a second procedure that executes `Erase`.
- It also verifies the caller can allocate the same array again after the ByRef Erase.
- This is a focused regression test of the existing reference-cell path in `invokeProcedureDeclaration` and the shared `executeReDim` / `executeErase` implementation; no duplicate array storage logic was introduced.
- Test commit: `5a48342`.
- Go tests have not been executed locally; CI status must be checked independently.
