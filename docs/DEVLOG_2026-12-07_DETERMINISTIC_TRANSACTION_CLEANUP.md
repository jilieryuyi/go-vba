# 2026-12-07 — deterministic multi-cell transaction cleanup

## Finding

A source review of `AutomationOwnedReferenceTransaction.Commit` found that it ranged over `tx.staged`, while `detachPrivateOwnersLocked` ranged over both staged and snapshot maps. Go deliberately does not guarantee map iteration order. Since releasing an Automation owner invokes external COM Release callbacks, the observable release sequence could vary between runs for the same transaction.

## Change

- Commit now publishes staged cell values in the already identity-sorted cell order.
- Private-owner detachment now builds a deduplicated cell list, sorts it by stable cell identity, then transfers staged owners and snapshots in deterministic groups.
- External Release callbacks remain outside transaction and cell locks.
- Added `TestAutomationOwnedReferenceCommitCleanupOrderIsDeterministicAcrossCells`: two superseded owners fail their first Release; Commit and RetryCleanup must both attempt them in reverse identity order (B, A), retain both failures, and preserve both committed values.

## Commits

- Runtime fix: `f1d2bcc5a61e62d1914b44ce787ccf0498906e92`
- Regression test: `dc557009522e19f2a70700d49e6d12242a87ca9e`

## Verification

No local Go toolchain was run. Do not claim formatting, compilation, unit tests, race, vet, or Windows Automation passed until CI actually executes the Go steps.

## Next

Audit other owner-transfer paths for map iteration that affects external callback order. Then add multi-cell rollback and conflict-cleanup ordering regressions, preserving deterministic identity ordering and callback-outside-lock guarantees.
