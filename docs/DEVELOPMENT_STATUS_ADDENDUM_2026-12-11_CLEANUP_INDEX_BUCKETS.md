# Cleanup dependency index bucket invariants and sparse graph coverage

Date: 2026-12-11

## Implementation

`CleanupDependencyRegistry.validateLocked` now rejects nil or empty adjacency buckets in both dependency indexes:

- Forward: `mustCompleteBefore[dependent]`
- Reverse: `dependentsByPrerequisite[prerequisite]`

Normal edge removal deletes empty buckets. A retained empty bucket is therefore treated as stale index bookkeeping rather than silently accepted.

## Regression coverage

`TestCleanupDependencyValidateRejectsEmptyIndexBuckets` covers nil and allocated-empty buckets in both indexes. Each subtest verifies both `Validate` and `SnapshotWithDependencies` report `ErrCleanupDependencyInvariant`, then removes the injected corruption and drains its tokens.

`TestCleanupDependencyValidateHandlesLargeSparseGraph` constructs 20,000 vertices with 2,000 disjoint edges and otherwise isolated vertices. It validates the graph, drains dependencies in the required order, completes isolated vertices, and validates the empty registry.

## Commits

- `85bcd167641d9267ed65f73011fb40b84339164b` — reject empty forward/reverse buckets.
- `0c30e665a67bbbf81a089743c2bcda23e48a9036` — nil/empty bucket regression matrix.
- `f539e05935808671ae08164dd38534fd951d5413` — large sparse graph regression.

## Verification boundary

The source and tests are committed. No local Go test, race, vet, or gofmt execution is available in this workflow. Do not infer a passing test result from the commits.

## Next

1. Add consistency tests for non-empty adjacency buckets with stale or mismatched edge entries.
2. Audit callback reentrancy and cleanup ownership transfers.
3. Restore actionable Linux and Windows CI execution.
