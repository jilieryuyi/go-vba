# Session handoff — SAFEARRAY copied interface lifetime (2026-12-07)

Latest test commit: `aca74563b953069de7556b7233893acfddff54d3` (VT_DISPATCH and VT_UNKNOWN).
Production implementation: `11e5a0335e4467ce76170a43934f83f216fae81c`.

The new Windows regression proves that VT_DISPATCH and VT_UNKNOWN elements copied from a SAFEARRAY remain independently owned after the source SAFEARRAY is destroyed. The fake COM reference counter checks all ownership transfers: source array ref, SafeArrayGetElement copy ref, decoded Go wrapper AddRef, temporary VARIANT clear, source array destroy, and final wrapper Release.

Next:
1. Obtain actual Go/Windows runner execution; current workflow jobs fail with no step metadata/logs.
2. Add equivalent VT_UNKNOWN and nested SAFEARRAY ownership lifetime cases.
3. Exercise deferred SafeArrayDestroy failure after the last read pin exits and prove the resource scope can retry the same pointer exactly once per attempt.
4. Audit whether all SAFEARRAY decoding paths preserve the temporary VARIANT cleanup obligation when element decoding fails partway through.
5. Resume VBA language/runtime feature work after the native Automation boundary is validated.

Do not mark the Windows SAFEARRAY path validated solely because the regression source exists.
