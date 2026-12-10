# Host transaction Unknown evidence consistency — 2026-12-10

## Finding

The durable registry record validator accepted an internally contradictory state: `Unknown` with both `CommitDecisionRecorded=true` and complete abort evidence.

That combination violates the transaction protocol. The commit-decision marker is monotonic and irreversible; once it is present, the operation cannot be resolved as Aborted. Abort evidence is only meaningful for an Unknown operation that has no recorded commit decision.

The recovery-result validator had the same gap, meaning an adapter could return a contradictory in-memory resolution even if a durable-record decoder rejected it.

## Fix

- Durable record validation now rejects Unknown + commit decision + abort evidence.
- Recovery resolution validation now rejects partial abort evidence, validates complete evidence, and rejects any abort evidence when the commit-decision marker is set.
- Added a regression covering validation, marshaling, and unmarshaling of a contradictory persisted record.

## Validation status

The changes are committed to the default branch. GitHub Actions runs inspected during this continuation report failed jobs but do not expose step details; no test pass is claimed.

## Protocol invariant

`CommitDecisionRecorded` is monotonic. An operation may be Unknown before the decision and later be proven Aborted with authoritative evidence. Once the commit decision is recorded, it may be Unknown while publication is reconciled, but it must never carry abort evidence or transition to Aborted.
