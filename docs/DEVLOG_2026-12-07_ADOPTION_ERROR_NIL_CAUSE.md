# Devlog — nil-safe adoption error formatting (2026-12-07)

## Audit finding

`AutomationAdoptionError` is an exported error type with exported fields. Callers can construct it directly, including a nil `Cause`. Its previous `Error()` implementation dereferenced `Cause` and could panic while formatting or logging the error.

## Change

Made `Error()` return stable fallback messages for nil causes, both with and without a retained cleanup scope. Added table-driven regression coverage.

This does not change successful adoption, ownership transfer, or cleanup behavior.

## Verification

The change and regression test are committed to `main`. GitHub Actions has not provided an executable test result: recent jobs complete without runner steps being reported. Full tests, race detector, and vet remain unverified.
