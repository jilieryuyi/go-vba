# Pre-effect recovery and terminal Conflict policy

Date: 2026-12-08

## Tests added

### Applying receipt, Host effect not started

`TestApplyingReceiptRecoversAfterReopenWhenHostEffectNeverStarted` persists an Epoch-N Applying receipt, stops before invoking the Host adapter, releases the owner lease, reopens the file-backed receipt journal, and recovers under a successor epoch. The successor observes ExpectedBefore, performs exactly one fenced Host mutation, and persists Applied at the successor epoch.

This complements the prior after-effect/before-Applied test. Together, the two tests cover both sides of the critical crash boundary:
- before Host effect: successor performs the effect once;
- after Host effect: successor observes ExpectedAfter and does not replay.

### Terminal Conflict receipt

`TestTerminalConflictReceiptIsNotSilentlyReopenedBySuccessor` proves that a higher lease epoch does not erase an existing Conflict receipt or automatically attempt a Host write. The executor now documents this policy explicitly: Conflict is fail-closed terminal evidence and requires an explicit operator/domain repair workflow.

Applied and Conflict have different meanings:
- Applied is successful terminal evidence and must not be replayed.
- Conflict is terminal evidence of an unexpected Host state and must not be silently reinterpreted by a new owner.

## Scope and limitations

These tests use the file-backed receipt journal and a contract test adapter. They do not establish cross-store atomicity or replace the production requirement that the Host adapter atomically enforce fencing epoch and conditional mutation at the Host transaction boundary.

The unknown-outcome path remains covered by the existing executor test. Combined WAL + manifest + receipt reconstruction after process restart remains future work.

## Validation

Changes committed. Local Go formatting and test execution have not been performed. Latest GitHub Actions status must be checked separately; a runner-allocation failure is not a source test result.
