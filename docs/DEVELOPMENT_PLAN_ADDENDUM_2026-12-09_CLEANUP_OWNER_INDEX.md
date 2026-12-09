# Development addendum — indexed cleanup dependency ownership

Date: 2026-12-09

## Implementation

- Added an owner-count index to `CleanupDependencyRegistry`.
- Registration increments the owner count.
- Both unconditional and compare-and-transfer handoffs update the index under the registry mutex.
- Completion decrements the current owner count and removes empty buckets.
- `PendingFor` now performs a direct map lookup rather than scanning every live token.
- `HasPendingBefore` checks only the requested prerequisite owners rather than scanning all pending tokens.
- `PendingOwners` now copies the maintained index into a detached snapshot.

For N pending obligations and K queried prerequisite owners, the previous phase check was O(N × K); it is now O(K). Owner-specific counts are O(1) average-case. The registry still retains the token map as the source of token identity and validation.

## Regression coverage

Added coverage for:
- Transfer to the same owner (must not change counts).
- Repeated Transfer and TransferFrom handoffs.
- Owner snapshots after completion.
- Owner-index cleanup after concurrent transfer/complete races.

## Validation

CI run: https://github.com/jilieryuyi/go-vba/actions/runs/48244595260

Both jobs terminated before executing any steps (`runner_id=0`, `steps=[]`). This is an infrastructure failure, not a passing or failing Go test result. The implementation and tests are committed but remain unverified by CI until a runner executes them.

## Follow-up

Add invariant-oriented stress coverage for randomized owner handoffs, and measure teardown phase-check cost under large pending-cleanup queues before considering further indexing or lock changes.
