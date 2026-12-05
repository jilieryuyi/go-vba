## 2026-12-05 — Automation retval to VBA function result

- Added TestExternalRetvalIsReturnedAsVBAFunctionValue, which parses and executes VBA assigning target.Transform(7) to a typed Long variable.
- The Type Library member declares ReturnType Long and a reserved [out, retval] parameter. The adapter verifies the retval slot is metadata-only (Missing, no caller reference) and returns Long(42) from InvokeDispatch.
- The VBA expression receives 42 from the adapter return value; the retval slot is not consumed as a source-level argument and is not exposed as an ordinary ByRef target.
- Clarifies the adapter contract: COM retval storage is normalized by the provider into the DispatchMemberInvoker return Variant.
- No test pass is claimed; latest GitHub Actions jobs continue to fail before runner allocation with steps=null.
- Next: validate retval metadata cardinality/direction and cover On Error GoTo/Resume Next for external output failures.

---
