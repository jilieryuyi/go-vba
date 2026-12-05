## 2026-12-05 — Automation retval contract and return type metadata

- Added ReturnType to runtime.DispatchRequest and populate it from typelib.Member.ReturnType so an Automation adapter can marshal the returned Variant according to the declared function type.
- Documented that [out, retval] is a reserved COM metadata slot, not a VBA source argument or caller ByRef write target; DispatchMemberInvoker's returned Variant is the VBA-visible function result.
- Added Type Library validation for zero or one retval parameter, and when present it must be a required [out] slot (not Optional, defaulted, or ParamArray).
- Added validation regressions for duplicate retval slots and invalid retval direction, plus a dispatch request regression for ReturnType propagation.
- Added parsed-source integration coverage in TestExternalRetvalIsReturnedAsVBAFunctionValue: adapter returns Long(42), and VBA assignment receives 42.
- No test pass is claimed; GitHub Actions runner allocation remains unavailable (`steps=null`).
- Next: exercise `On Error GoTo`/`Resume Next` around failed external output writes and audit return-type conversion behavior.

---
