# 2026-12-08 — Retry pending IUnknown ByRef Release

## Regression added

Added `TestNativeAutomationUnknownByRefCloseRetriesPendingReleaseFailure` to the Windows/amd64 ByRef tests.

The test drives a failed caller writeback so the decoded IUnknown remains pending, then injects a panic into the pending wrapper's Release attempt during Close. It asserts that:

- Close reports the callback failure rather than claiming cleanup succeeded;
- the pending wrapper and native ByRef allocation remain available for retry;
- the shared reference cell has already been reset, avoiding a second owner being published;
- a later resource-scope Close retries the still-owned pending reference;
- successful retry clears pending state and frees the native ByRef allocation.

The test now checks the intermediate count as well: after the first failed Close there must have been two Release callbacks (the shared-cell clone and the pending wrapper's failed attempt); after retry there must be three total (the successful pending wrapper retry). This makes the ownership-release ordering explicit rather than checking only the final count.

## Commit

- Test commit: `7e6d249f77ac636cca3f8a9afc36e97009853254`.

## Verification

No Windows/amd64 test command was run. The test is committed but not verified by execution. In particular, the expected callback ordering/count must be confirmed on a real Windows runner.

## Follow-up

Run the focused test first on Windows/amd64. If the Release count differs, inspect the actual reference-cell replacement cleanup semantics before changing the expectation. Then run the full runtime test suite and race/vet checks.
