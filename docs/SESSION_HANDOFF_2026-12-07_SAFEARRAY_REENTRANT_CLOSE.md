# Session handoff — SAFEARRAY reentrancy (2026-12-07)

Latest production commit: `11e5a0335e4467ce76170a43934f83f216fae81c`.
Latest regression commit: `5ed0f87f2d4142d33e5afa06b36708cf1b94cbb5`.

The Windows SAFEARRAY adapter now pins active reads and defers destruction requested from reentrant COM callbacks until the native read finishes. It no longer holds `closeMu` across SafeArrayGetElement or SafeArrayDestroy. Temporary VARIANT cleanup is also executed outside the array lock.

Next audit:
1. Check all SAFEARRAY call sites for assumptions that Close always completes synchronously. In particular, ensure `ErrAutomationResourceCleanupInProgress` is retained by the owning AutomationResource and retried.
2. Audit native VARIANT clear/decode paths for locks held across AddRef/Release.
3. Add a success-path ElementWithScope regression proving a copied interface VARIANT remains valid after the source SAFEARRAY is destroyed.
4. Run Windows/amd64 tests; no successful run is currently claimed.
5. Resume VBA language/runtime compatibility implementation after the native boundary is stable.

Do not state that Windows tests passed without real runner output.
