# Cleanup dependency graph cycle validation

Date: 2026-12-11

## Implementation

`CleanupDependencyRegistry.validateLocked` now runs iterative Kahn topological validation after checking forward/reverse dependency index consistency.

The regular mutation API, `AddCleanupDependency`, already rejects newly introduced cycles. This additional validation protects diagnostics and adapter health checks from an internally corrupted graph where both indexes agree but encode a cycle.

Complexity is O(V+E), and the implementation is iterative to preserve deep-graph safety.

## Regression

`TestCleanupDependencyValidateRejectsConsistentCycle` injects a three-node cycle into both dependency indexes, then verifies:

- `Validate()` returns `ErrCleanupDependencyInvariant` and identifies the cycle.
- `SnapshotWithDependencies()` still returns the best-effort token/edge snapshot together with the invariant error.
- Repairing the test-only corruption allows all tokens to complete and the registry to validate again.

## Commits

- `d1533ddcf65f7298b3c5b42594578e4264170a56` — iterative cycle validation.
- `2cb9972bbc502ec1762d2aebaafe680b97df06ff` — regression test.

## CI / verification

GitHub Actions run `48670074687` was created for the regression commit. Both Linux and Windows jobs ended in failure with empty step lists and no logs. This is not actionable evidence of a source-level failure and is not a test pass. No local full-tree Go test was run.

## Next

1. Restore actionable Linux and Windows CI runner execution.
2. Add invariant tests for empty/orphan dependency-index buckets.
3. Exercise graph validation on larger sparse graphs.
4. Continue auditing cleanup ownership transfers and reentrant callbacks.
