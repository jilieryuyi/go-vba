# Session handoff — SAFEARRAY copied interface lifetime (2026-12-07)

Latest tests: `aca74563b953069de7556b7233893acfddff54d3` (VT_DISPATCH/VT_UNKNOWN), `5e9677c7e559b844eff94b8704dbc6b537da4bfa` (nested SAFEARRAY), and `7f543591e1b636645e987a09abf8bd9d8a1ba2aa` (deferred destroy failure retry).
Production implementation: `11e5a0335e4467ce76170a43934f83f216fae81c`.

The new Windows regression proves that VT_DISPATCH and VT_UNKNOWN elements copied from a SAFEARRAY remain independently owned after the source SAFEARRAY is destroyed. The fake COM reference counter checks all ownership transfers: source array ref, SafeArrayGetElement copy ref, decoded Go wrapper AddRef, temporary VARIANT clear, source array destroy, and final wrapper Release.

Next:
1. Obtain actual Go/Windows runner execution; current workflow jobs fail with no step metadata/logs.
2. Add partial element-decode failure coverage proving cleanup obligations for all previously copied native VARIANT elements and decoded COM references are retained for retry.
3. Run the Windows/amd64 focused SAFEARRAY tests and full native Automation suite on an actual runner; inspect job logs rather than relying on status alone.
4. Audit whether all SAFEARRAY decoding paths preserve the temporary VARIANT cleanup obligation when element decoding fails partway through.
5. Resume VBA language/runtime feature work after the native Automation boundary is validated.

Do not mark the Windows SAFEARRAY path validated solely because the regression source exists.
