## 2026-12-05 — Follow-up correction to forwarded UDT ByRef fixture

- Corrected the newly added Go test fixture's embedded VBA source separators from literal backslash sequences to actual newlines.
- Correction commit: `af77a575`.
- The test remains unverified: no workflow run is currently associated with this correction commit, and no local Go execution was performed.

---

## 2026-12-05 — Forwarded fixed-string ByRef through a UDT array field

- Added `TestStandardProcedureForwardedByRefFixedStringUDTArrayFieldPreservesWidth`.
- The test passes `records(1).Name` through a `Forward(ByRef target As String * 5)` procedure into a second procedure, then applies `RSet`.
- It verifies the original UDT array field receives the padded value `  abc`, covering reference identity across the UDT-array l-value and nested procedure frame.
- Commits: `c28a2088` (regression), `e77449e4` (work-batch record).
- No local Go tests were run. Latest checked Actions run `47538721851` had both jobs fail with `steps: null` and no logs; this is not evidence of a source/test failure or a pass.

Next: expand the fixed-string ByRef matrix to nested UDT fields and procedure-local storage, then obtain an actual Go 1.23 test run. Keep Office differential claims separate from interpreter-only coverage.

---

undefined