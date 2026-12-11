# Dense cleanup dependency traversal frontier

Date: 2026-12-11

## Implementation

`CleanupDependencyRegistry.AddCleanupDependency` now marks each vertex visited when it is enqueued by the iterative cycle-detection worklist. Previously, a converging dense DAG could enqueue the same vertex once per incoming path before its first pop. The traversal remained bounded by the edge count, but its temporary frontier could grow to O(E).

Mark-on-enqueue keeps each vertex in the worklist at most once, bounding temporary traversal storage to O(V) while preserving O(V+E) time for the reachability check. The iterative approach also avoids recursive stack growth.

## Regression

`TestCleanupDependencyCycleDetectionBoundsDenseGraphFrontier` constructs a 72-vertex dense DAG, validates it, rejects the back edge that would create a cycle, and validates that the rejected mutation leaves the graph unchanged.

## Verification

The source and regression are committed together. No local Go test or race run was available in this workflow; CI results must be inspected independently and are not inferred from the commit.

## Next

1. Add deterministic property-style graph mutation coverage against a simple reference model.
2. Continue auditing cleanup ownership transfer and reentrant callback paths.
3. Restore actionable Linux and Windows CI execution.
