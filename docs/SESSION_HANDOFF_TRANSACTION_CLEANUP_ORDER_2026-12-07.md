# Session handoff — transaction cleanup acquisition order (2026-12-07)

## Completed this slice

- Found that deterministic map traversal alone was insufficient: the private-owner list also needed to reflect actual acquisition chronology.
- Corrected `detachPrivateOwnersLocked` to append begin-time snapshots before later staged owners. Since `closeOwners` releases the list backwards, staged values now release before snapshots.
- This fixes Rollback and Commit-conflict cleanup ordering while keeping callbacks outside transaction locks.
- Added `TestAutomationOwnedReferenceRollbackCleanupUsesReverseAcquisitionOrder`, asserting staged-B, staged-A, snapshot-B, snapshot-A even when Begin receives cells in reverse order.
- Commits:
  - `2dc18a397b67c0bc9be5d5d05d6175309383c8db` — ordering correction
  - `cdf5db0f16faec01b7ddf20d895648a269597d38` — regression test
  - `639e6e467774ce51316c11330fbeac2c1531242d` — devlog

## Earlier deterministic ordering work

- Commit publication now walks sorted cell identities.
- Private owner detachment deduplicates and sorts cells.
- Multi-cell Commit cleanup test asserts stable B-then-A callback order.

## Verification

No local Go toolchain was run. Check GitHub Actions for actual runner allocation and executed steps before claiming formatting, compilation, tests, race, or vet passed.

## Next

1. Add multi-cell conflict cleanup ordering coverage.
2. Review Begin transaction partial-construction cleanup for deterministic reverse acquisition ordering.
3. Add a blocking callback test with concurrent RetryCleanup during Commit post-publication cleanup. Verify no in-flight owner is released twice and reentrant pending work survives.
