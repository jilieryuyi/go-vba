# Development addendum — Class lifecycle panic formatting

Date: 2026-12-09

## Problem

The Class lifecycle boundaries converted panics from `Class_Initialize` and `Class_Terminate` into errors, but formatted recovered values with `%v`. A panic payload may implement `fmt.Stringer` with a `String()` method that itself panics. In that case, the recovery handler could panic while trying to report the original panic, defeating the lifecycle boundary.

## Change

- Added `safeLifecyclePanicMessage`, which contains panics raised while formatting a recovered lifecycle panic payload.
- Both `invokeClassInitialize` and `invokeClassTerminate` now use the safe formatter.
- Normal string panic payloads retain their useful diagnostic text; hostile formatters produce a stable fallback message.

## Regression coverage

`TestClassLifecycleBoundariesContainPanickingPanicPayloadFormatter` exercises both lifecycle boundaries with a panic payload whose `String()` method panics. It verifies both boundaries return errors whose own `Error()` methods remain safe.

## Validation

The implementation, regression test, and this addendum are committed to `main`. GitHub Actions has reported failures on recent runs, and the available job metadata does not include steps or downloadable logs. No local Go test execution is claimed.
