# Development status addendum — concurrent commit recovery (2026-12-08)

## Problem

Two recovery workers can read the same durable `CommitDecided` operation and both invoke the publisher. The publisher contract is idempotent by stable OperationID. The first worker may persist `Committed`; the second worker's compare-and-transition then observes a state conflict even though the same operation has already reached the exact committed result.

## Change

- [x] When the final compare-and-transition fails, re-read the authoritative registry state.
- [x] Validate the reread resolution against the requested domain, operation ID, and fingerprint.
- [x] Treat the race as successful only when the registry is already `Committed` with the identical result token.
- [x] Preserve the conflict when the committed token differs or the state is not committed.
- [x] Add a two-worker barrier test that forces both workers to enter the idempotent publisher before either can transition the registry.

Files:
- `host_argument_transaction_recovery_coordinator.go`
- `host_argument_transaction_recovery_coordinator_concurrency_test.go`

Commits:
- `1da7cb32a502b07227e53bfccd8d408f0170a90b` — converge identical concurrent recovery completion.
- `92b432c48aac6fcb262fd35c978e0451fce6559b` — add concurrent recovery regression.

Validation is pending CI execution. The publisher may still be called by multiple recovery workers; it must remain idempotent by OperationID. This change makes the registry outcome converge and does not claim exactly-once external side effects.

## Follow-up: publisher success/failure races

A second race was identified after the initial convergence fix:

- A worker whose publisher fails may persist `Unknown` with the irreversible commit-decision bit.
- Another worker may already have successfully published the same operation but still be trying to transition from its earlier `CommitDecided` snapshot.
- The successful worker must be allowed to complete `Unknown -> Committed` when the decision bit is set.

The coordinator now:
- Re-reads after failed `CommitDecided -> Committed` transitions.
- Completes `Unknown -> Committed` only when `CommitDecisionRecorded` is true.
- Accepts an already-Committed record only when its result token exactly matches.
- Re-reads after a failed publisher's attempt to mark Unknown, so a concurrent durable Committed result takes precedence.

Additional regression coverage:
- Successful publication racing with a failed worker that records Unknown.
- Failed publication observing a competing worker's already committed result.

Commits:
- `d342fc00d00f4917da16ba88d7d615fcd80a2bfc` — reconcile failed publisher against concurrent commit.
- `d5c7c898fe703fcf1567056b5afc69fba6a0cd76` — test failed publisher racing with commit.
- `8e339a01c2b5f8538c4e9bfec1bb27a7004dc0ee` — complete successful publication from Unknown with recorded decision.
- `b0c7d646d4d2b10ec2451d30b93f26a62461f1b9` — test successful publication after Unknown race.

Validation remains subject to GitHub Actions runner availability.
