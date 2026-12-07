# 2026-12-08 — Aliased IUnknown ByRef cleanup retry after caller writeback failure

## Regression added

Added `TestBuildNativeDISPPARAMSUnknownAliasRetriesPendingReleaseAfterWritebackFailure` to `internal/runtime/automation_dispatch_windows_test.go`.

The test combines three previously separate conditions in one native Invoke parameter build:

- Two same-type `VT_UNKNOWN|VT_BYREF` arguments alias the same caller storage and therefore share one native cell.
- The server writes a non-NULL interface pointer, but the first caller-storage writeback fails. The decoded value must remain owned and retryable rather than being discarded or AddRef'd again.
- During resource-scope teardown, the pending wrapper's second Release callback panics after the shared cell's clone has been released. The failed Close must retain the pending wrapper and native allocation; a later scope Close must retry the outstanding Release exactly once.

The assertions pin the expected accounting: one AddRef; one failed caller writeback; two Release callbacks before the cleanup retry (cell clone plus failed pending wrapper); and three total Release callbacks after successful retry.

## Commits

- Test addition: `793c2bb328f610a2ad4f8e316a3b12f41b1dad31`.
- Assertion refinement: `e71efd6128e7073af1b0b30c6d5cfba478ffa48f`.

## Verification

The test is committed but has not been executed in this environment. Do not report it as passing. Windows/amd64 compilation, gofmt, focused test, full test suite, race detector, and vet remain pending until an actual runner starts and provides logs.

## Next

- Obtain a real Windows/amd64 execution for this combined regression.
- Add equivalent aliased `VT_DISPATCH` coverage, then test mixed interface aliases across caller writeback and cleanup retry.
- Audit scope teardown ordering when one aliased ByRef argument retains a pending COM reference and another unrelated argument fails cleanup.
