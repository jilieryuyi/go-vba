# Development addendum — Host ByRef callback error formatter safety

Date: 2026-12-09

## Problem

Host ByRef recovery callbacks may return arbitrary Go errors. An error implementation can panic from `Error()`. Directly formatting such an error while updating recovery state can trigger a second panic; even if the state transition succeeds, placing the original error directly in an aggregate can make the aggregate's later `Error()` call panic.

## Change

- Added a safe diagnostic formatter for callback errors.
- Added a wrapper with a stable, precomputed message and `Unwrap()`, preserving `errors.Is` / `errors.As` while preventing aggregate formatting from invoking the hostile formatter again.
- Applied safe formatting to lease acquisition, lease release, and Host ByRef write failures.
- Kept callback execution and formatting outside the recovery mutex.

## Regression coverage

`TestByRefRecoveryContainsPanickingCallbackErrorFormatter` uses a Host reference whose first write returns an error with a panicking `Error()` method. It checks safe aggregate rendering, preservation of the underlying cause via `errors.Is`, durable failed-task diagnostics, recovery guard reset, and successful retry.

## Validation

The implementation and regression test are committed to `main`. GitHub Actions results for recent changes have been failing; no successful CI run is claimed for this batch.
