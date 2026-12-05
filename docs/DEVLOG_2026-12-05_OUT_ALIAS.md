## 2026-12-05 — External [out] ByRef alias identity

- Added TestExternalOutArgumentsPreserveAliasedCallerStorage using parsed VBA source that calls FillBoth value, value.
- The adapter verifies both output references expose the same DispatchReferenceIdentity, writes 11 through the first reference, reads 11 through the second, then writes 12 through the second.
- The caller variable finishes at 12. This proves duplicate ByRef arguments preserve shared storage identity and write-through behavior across the Automation dispatch boundary.
- No test pass is claimed; CI runner allocation remains unavailable and the Go 1.23 job has no execution steps/logs.
- Next: cover mixed [in,out] and [out] aliases, then cover On Error GoTo/Resume Next behavior for a write-back failure.

---
