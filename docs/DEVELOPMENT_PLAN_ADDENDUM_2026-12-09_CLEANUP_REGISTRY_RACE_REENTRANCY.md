# Development addendum — cleanup dependency race and formatter reentrancy

Date: 2026-12-09

## Implementation

This batch strengthens the cleanup dependency registry at the boundary between ownership handoff and completion.

1. `CleanupDependencyToken.RecordFailure` now formats callback errors before acquiring the registry mutex. Error values are supplied by cleanup callbacks and can execute arbitrary code in `Error()`; invoking that method under the registry lock could deadlock if formatting inspects the token or registry.
2. Panic recovery remains in place for defective error formatters. A panicking formatter produces the stable fallback diagnostic `cleanup error formatter panicked`.
3. Added a 300-iteration concurrent `TransferFrom` versus `Complete` regression. Each race must serialize to one of two valid outcomes: ownership transfers and then completes, or completion wins and the stale transfer is rejected. Both outcomes must leave no pending token and a valid owner index.

## Regression coverage

- `TestCleanupDependencyTransferFromRacesCompletionWithoutLeakingObligation`
- `TestCleanupDependencyRecordFailureFormatsReentrantErrorOutsideLock`
- Existing panic-formatting and atomic snapshot tests remain in place.

## Validation

Changes were committed to `main`. GitHub Actions for the preceding commits continue to report failure without usable step metadata or downloadable logs (the job log endpoint returns BlobNotFound). The current batch must not be described as CI-verified until a runner provides actionable output.
