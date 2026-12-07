# Devlog — nil-safe Automation clone errors (2026-12-07)

## Audit finding

`AutomationCloneError` is an exported error type with exported fields. A caller can construct it with a nil `Cause`. The previous `Error()` implementation dereferenced that field and could panic during logging or error wrapping.

## Change

Added stable fallback messages for nil causes, distinguishing errors that still retain rollback cleanup from errors without pending cleanup. Added table-driven regression coverage for both cases.

This mirrors the nil-safe contract already applied to `AutomationAdoptionError`; it does not alter clone or rollback behavior.

## Verification

Changes are committed to `main`. GitHub Actions has not yet supplied a run with visible test steps; no passing test result is claimed.
