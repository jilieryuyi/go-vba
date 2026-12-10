# One-sided cleanup dependency index regression

Date: 2026-12-11

Added `TestCleanupDependencyValidateRejectsOneSidedEdges` covering two corrupted states:

1. Forward edge exists in `mustCompleteBefore`, but reverse edge is absent.
2. Reverse edge exists in `dependentsByPrerequisite`, but forward edge is absent.

Both cases require `Validate` and `SnapshotWithDependencies` to return `ErrCleanupDependencyInvariant`. The snapshot assertion preserves the best-effort edge view: the forward-only case reports one edge; reverse-only corruption reports zero forward-derived edges. Each fixture is repaired and the tokens are completed.

Commits:
- `1cc31956c0806c2b2e73e08d2ecf43146ce61f0a` — regression test.
- `14ac42c71e5fa2a57e3dfd3e9639fb0095d81983` — snapshot cardinality expectation correction.

Verification: not run locally. The latest known Actions jobs failed before exposing steps/logs, so no test pass is claimed.

Next: continue callback reentrancy and ownership-transfer audit, and restore actionable CI.
