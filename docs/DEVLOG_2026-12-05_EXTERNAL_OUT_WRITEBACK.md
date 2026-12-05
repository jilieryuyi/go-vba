## 2026-12-05 — External [out] write-back type enforcement

- Added `TestExternalOutDispatchUsesCallerDeclaredTypeOnWriteback` with convertible and invalid output values.
- The fake Automation adapter verifies that a Type Library `[out] Long ByRef` parameter receives `Empty` on entry while retaining a live caller reference.
- A returned String `42` is converted by the caller's declared VBA Long variable and stored as 42. A non-numeric String fails at `DispatchReference.Write`; the caller value remains 7.
- Clarified the public runtime `DispatchReference` contract: caller-declared type/object/declaration rules apply; failed conversion does not publish a partial value; successful writes remain immediate if the host call later fails.
- This is committed regression coverage and contract documentation. No test execution is claimed until a Go 1.23 runner completes the suite with usable logs.
- Next: cover Optional `[out]` omission versus an explicitly supplied `Missing`, then exercise `[out]` conversion and ByRef failure behavior through parsed VBA procedures and `On Error Resume Next`.

---
