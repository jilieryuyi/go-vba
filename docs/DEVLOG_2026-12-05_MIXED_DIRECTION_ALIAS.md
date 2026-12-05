## 2026-12-05 — Mixed [in,out]/[out] ByRef aliases

- Added TestExternalMixedInOutAndOutArgumentsPreserveAliasSemantics using parsed VBA source that passes one variable to an external [in,out] Long parameter and an [out] Long parameter.
- The adapter receives the caller's initial value (3) for [in,out], Empty for [out], and the same DispatchReferenceIdentity for both arguments.
- Writing 21 through [in,out] is immediately visible when reading the [out] alias; writing 22 through [out] becomes the final caller value.
- This verifies that parameter direction changes the dispatch input value, not the identity of the caller-owned storage location.
- No test pass is claimed; GitHub Actions continues to fail before runner allocation with steps=null.
- Next: cover On Error GoTo and Resume Next for output write-back failures, then inspect retval handling for Automation function returns.

---
