# Development log — Applied receipt ahead of WAL commit decision

Date: 2026-12-11

## Scope

Added `TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision`, a subprocess crash/reopen regression test for a cross-store ordering window:

- The operation WAL has a durable `Prepared` resolution and fencing epoch.
- The worker writes the mutation receipt journal through `Applying` and then `Applied`.
- The worker exits before recording the operation-level `CommitDecided` transition.
- A fresh process reopens the WAL and receipt journal and audits both stores together.
- The audit must report the Prepared resolution and fully Applied batch as consistent.
- Recovery records the commit decision and terminal committed resolution from the already-durable receipt progress, without invoking a Host adapter or appending another receipt version.

The test checks that the receipt journal still has exactly versions 1 and 2 after recovery.

## Commit

- `f9024f3` — `test: recover applied receipt before WAL commit decision`

## Validation status

This test has been committed, but no successful Go test result is available yet. CI status must be checked separately; a workflow job without runner execution details is not evidence of a passing or failing Go test.

## Invariant and limitation

The test covers the state where an `Applied` receipt is already durable and the WAL has not yet recorded its commit decision. It does not prove that an arbitrary Host-side mutation can be safely replayed when the process crashes before the `Applied` receipt is persisted. That earlier ambiguity still requires Host-side idempotency or an atomic Host mutation-plus-receipt transaction, followed by fresh Host observation during recovery.
