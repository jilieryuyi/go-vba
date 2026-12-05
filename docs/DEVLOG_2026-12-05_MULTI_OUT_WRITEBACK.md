## 2026-12-05 — Multiple external [out] writes and partial completion

- Added `TestExternalMultipleOutWritesKeepEarlierSuccessfulWriteWhenLaterWriteFails`, executing a parsed VBA procedure with two `[out] Long ByRef` parameters under `On Error Resume Next`.
- The adapter writes 10 to the first caller variable, then attempts an invalid String write to the second. The first write remains visible, the second caller variable retains its previous value, and VBA captures Err.Number 13 before continuing.
- This explicitly documents ordinary DispatchReference semantics: successful ByRef writes are immediate and are not rolled back because a later output write fails. Host adapters requiring all-or-nothing behavior must stage their output values before publishing them.
- The previous single-output regression also now expects VBA Type mismatch error 13, rather than the generic application-defined error number.
- No local Go test execution is claimed; Actions jobs continue to fail before runner allocation with no steps/logs.
- Next: cover `On Error GoTo` plus `Resume Next` for this multi-output failure, then test duplicate output aliases where two parameters target the same caller variable.

---
