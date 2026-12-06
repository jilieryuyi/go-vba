# 2026-12-07 — Preserve irreversible CommitDecided across Unknown

## Defect

The operation registry previously allowed both `Prepared -> Unknown -> Aborted` and `CommitDecided -> Unknown -> Aborted`. Those paths were indistinguishable after the state became Unknown. The latter is unsafe: once the coordinator durably records CommitDecided, a later loss of outcome knowledge must not permit the operation to be declared Aborted.

## Change

- Added the monotonic `CommitDecisionRecorded` bit to `HostArgumentTransactionResolution`.
- Entering CommitDecided records the bit.
- Leaving CommitDecided for Unknown preserves it.
- Unknown with a recorded commit decision may resolve to Committed, but cannot resolve to Aborted.
- Prepared -> Unknown -> Aborted remains supported when no commit decision was recorded.

## Regression coverage

- CommitDecided -> Unknown preserves the decision bit.
- Unknown after CommitDecided rejects Aborted and accepts Committed.
- Prepared -> Unknown -> Aborted remains valid.

## Compatibility note

The new field is additive for Go struct users and serialized registries. Durable adapter implementations must persist it atomically with the operation state. When migrating existing records, a record whose state is CommitDecided must be interpreted as having a recorded commit decision. Existing Unknown records cannot reveal whether they previously passed through CommitDecided; adapters must conservatively classify ambiguous legacy Unknown records as commit-decided unless they can prove otherwise.

## Verification

- Code and regression tests committed to main.
- CI runner allocation and executed test steps must be checked before claiming test success. No local Go test result is claimed in this session.


## Follow-up: validate coordinator responses

- Idempotent Begin now validates the commit-decision invariant in every returned resolution: Prepared and Aborted cannot carry a commit decision; CommitDecided and Committed must carry it; Unknown may carry either value but must not return a transaction handle.
- Added a regression test rejecting a Committed response that omits the durable commit-decision marker.
- Follow-up commits: response validation 0ab3b40a; committed fixture 5dcc7ccd; regression 6817aa0e.
