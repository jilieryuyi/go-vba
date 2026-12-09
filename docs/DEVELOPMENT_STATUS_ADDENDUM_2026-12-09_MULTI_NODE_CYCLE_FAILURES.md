# Development status addendum — 2026-12-09: multiple cleanup failures in class cycles

## Scope

Extended the class-instance mutual-reference cleanup coverage from a single failing node to a three-node ownership cycle in which every node owns an independently failing Automation resource.

## Test added

- `TestThreeNodeCycleRetainsMultipleFailedCleanupNodesForRetry` constructs three real Class Modules and links them in a closed object-reference cycle.
- Each node owns a resource whose first `Close` attempt fails and whose subsequent attempt succeeds.
- The initial release is initiated from one root. The test checks that each reachable resource receives an initial cleanup attempt, a node whose resource cleanup failed is not reported as disposed, and each `Class_Terminate` callback runs exactly once.
- A retry pass starts from every instance that remains undisposed. The test then requires all three instances to be disposed, each resource to have been retried, and no `Class_Terminate` callback to run a second time.
- Finally, `EvaluationContext.Close` must complete without leaving cleanup errors.

## Correctness boundary

This is regression coverage for multi-node partial cleanup and retryability. It does not claim that arbitrary object-reference cycles are collected without an explicit release path, nor does it establish race-freedom under the Go race detector. Those remain separate verification tasks.

## Verification

The GitHub Actions run for the preceding import-fix commit `179dc250e0790fe10f6d1b5defb2c44ef0c73831` completed with failure in both the general Go test job and Windows native Automation job. GitHub returned no step summaries, and the job-log endpoint did not provide retrievable logs, so the failure cause is undetermined. The new test has been committed but has not been executed locally in this environment; CI must be used to establish whether it compiles and passes.

## Next work

1. Inspect the next CI run and obtain actionable job logs before treating the test suite as green.
2. Add an explicit concurrent retry test for two callers racing to retry the same partially disposed instance.
3. Exercise `EvaluationContext.Close` while cycle cleanup is in progress and verify the documented retry/error contract.
4. Audit instance-registry behavior after failed cycle cleanup to ensure pending instances remain reachable for retry and are unregistered only after complete cleanup.


## Registry reachability follow-up

The multi-node retry test now also snapshots `ctx.classInstances` after the first failed unwind. Every node whose cleanup is incomplete must remain registered; any node already fully disposed must be absent. After the retry pass, the context registry must be empty before final context shutdown. This closes the earlier gap where the test checked only per-instance disposed flags without verifying that the context retained a retry path.
