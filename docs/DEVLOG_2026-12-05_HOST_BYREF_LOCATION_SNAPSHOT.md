# 2026-12-05 — Host ByRef location snapshot phase

## Code changes

- Extracted Host ByRef identity sampling from the main invocation method into `snapshotHostArgumentLocations`.
- The helper validates the participating parameter/reference shape, samples each optional identity callback once, and builds the invocation-local alias registry.
- The invocation pipeline now treats this result as an immutable preflight snapshot. Lease grouping, array metadata checks, alias validation, versioned-provider selection, and staging continue to consume the captured identity map.
- Added focused tests for one-time identity sampling, alias registry reuse, and nil ByRef reference rejection.

## Why this boundary matters

The transaction bridge must negotiate the complete Host location set before the first Host read. Keeping identity sampling in one explicit phase prevents later transaction integration from accidentally re-invoking adapter callbacks or deriving a different alias graph halfway through an invocation.

## Compatibility

No public API or default write-back semantics changed. This refactor does not begin a Host transaction and does not claim atomic multi-location commit support.

## Verification

The changes are committed on `main`. GitHub Actions has repeatedly reported failure without populated job steps or downloadable logs; local Go tests were not run in this environment. Test status remains unverified.
