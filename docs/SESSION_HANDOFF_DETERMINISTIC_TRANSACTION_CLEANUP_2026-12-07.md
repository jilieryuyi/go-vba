# Session handoff — deterministic multi-cell cleanup (2026-12-07)

## Completed

- Source review found nondeterministic external Release callback order caused by ranging over transaction maps in Commit and private-owner detachment.
- Commit now uses the already identity-sorted cell slice when publishing staged values.
- `detachPrivateOwnersLocked` now deduplicates and sorts cells by stable identity before transferring staged owners and snapshots.
- Added `TestAutomationOwnedReferenceCommitCleanupOrderIsDeterministicAcrossCells`. It begins a transaction with cells supplied in reverse order, stages both values, forces both superseded owners to fail their first Release, and asserts Commit and RetryCleanup both run callbacks in B-then-A order. It also verifies both new values remain committed at version 1.
- Runtime commit: `f1d2bcc5a61e62d1914b44ce787ccf0498906e92`.
- Test commit: `dc557009522e19f2a70700d49e6d12242a87ca9e`.
- Devlog commit: `4c8396cb863e7b16e9eff98fbda67ce160b3fcc2`.

## Invariants preserved

- No external Clone/Release callback is invoked while transaction or cell locks are held.
- A post-publication cleanup failure does not roll back committed values.
- Failed owners remain retryable and retain deterministic reverse-identity cleanup order.

## Verification status

No local Go toolchain was run. No push workflow run is visible for the latest documentation commit. Formatting, compile, unit, race, vet, and Windows Automation remain unverified.

## Next

Audit other transaction owner-transfer paths for map iteration affecting callback order. Add matching multi-cell Rollback and conflict-cleanup ordering regressions, then inspect multi-owner Commit cleanup with concurrent RetryCleanup calls.
