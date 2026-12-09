# Development addendum — Host ByRef writeback error formatting

Date: 2026-12-09

## Problem

The public `HostByRefWritebackError.Error()` formatted its commit error with `%v`. A Host adapter can return an arbitrary Go error whose `Error()` method panics. That meant callers could trigger a new panic merely by formatting the interpreter's returned writeback error, even after the recovery queue had safely retained the failed compensation.

## Change

- `HostByRefWritebackError.Error()` now uses the safe Host ByRef error formatter.
- A missing commit error receives a stable fallback diagnostic.
- `Unwrap() []error` remains unchanged, preserving access to the original commit and compensation causes through `errors.Is` and `errors.As`.

## Regression coverage

`TestHostByRefWritebackErrorSafelyFormatsPanickingCommitError` verifies that rendering the public writeback error does not panic, includes the formatter-failure diagnostic and pending compensation count, and preserves the underlying commit cause.

## Validation

Implementation, regression test, and this addendum are committed to `main`. Recent GitHub Actions runs continue to report failures; their step metadata and logs are unavailable, so this change is not claimed as CI-verified.
