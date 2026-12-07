# 2026-12-08 — Mixed VT_UNKNOWN / VT_DISPATCH transaction cleanup

## Scope

Add a multi-cell regression covering mixed COM interface VARTYPEs in one ownership-aware ByRef transaction.

## Change

Added `internal/runtime/automation_owned_reference_mixed_dispatch_unknown_commit_cleanup_test.go`.

The test constructs one `VT_UNKNOWN` cell and one `VT_DISPATCH` cell, stages both replacements in one `StageBatch`, and injects an independent first-Release failure into each interface family.

It asserts:

- Commit reports `AutomationOwnedReferenceCommitCleanupError`.
- The returned error tree preserves both original failures through `errors.Is`.
- Both staged values are published exactly once even though superseded-value cleanup fails.
- The transaction remains committed but cleanup-incomplete until retry.
- `RetryCleanup` discharges both failed obligations without republishing either value or advancing either cell version.
- Both interface classes receive a successful retry.

## Verification

The regression was committed to `main`; it has not been executed in this environment. Do not claim gofmt, focused tests, full tests, race detection, vet, or Windows native Automation tests passed. The latest Actions jobs returned no runner/step details and their log artifacts were unavailable (BlobNotFound); verify on a functioning runner before treating the regression as green.
