# 2026-12-08 — Preserve panic(nil) at the Automation resource cleanup boundary

## Change

- Added AutomationResourceCleanupPanicError, preserving the exact panic payload in Value.
- Implemented multi-error unwrapping so errors.Is continues to match ErrAutomationResourceCleanupPanicked and also matches an error-valued panic payload.
- Changed runAutomationResourceCleanup to use an explicit normal-completion flag rather than recovered != nil. This handles panic(nil) under GODEBUG=panicnil=1.
- Added tests for string payload preservation and a subprocess that explicitly exercises legacy panicnil behavior.

## Validation

No Go test execution is claimed. GitHub Actions runner allocation remains unavailable in recent runs; the new regression is committed and awaits execution.
