# P10-11 — Context-level recovery queue aggregation

Date: 2026-12-09

## Changes

- Added `HostByRefContextRecoveryStats`, which combines the registered class-instance count, number of instances with pending recovery, and the sum of per-instance `HostByRefCompensationQueueStats` counters.
- Added `EvaluationContext.HostByRefRecoveryStats()`. It iterates the context-owned `classInstances` registry and obtains each instance's queue summary through its own recovery mutex.
- Exported the aggregate value type from the public `govba` package.
- The aggregate is deliberately a point-in-time context view, not a new owner or scheduler. It does not retry callbacks, mutate queues, or transfer recovery responsibility.
- Documented that `EvaluationContext` lifecycle operations are not safe for concurrent use; callers must coordinate this aggregate read with execution and `Close`.
- Class instances remain registered when disposal fails and are unregistered only after owned resources have been released, preserving recovery visibility for subsequent context `Close` retries.

## Tests

- Added `TestEvaluationContextAggregatesHostByRefRecoveryQueues` with two registered instances, mixed failure kinds, lease states, aggregate counters, and post-unregister behavior.

## Commits

- Aggregate type: `b2b4aa9`
- Context aggregation: `4c8b040`
- Public type alias: `68c8329`
- Regression test: `36de09b`

## Verification

Workflow run `48127787016` was queued when first checked. Await a completed run and inspect job logs before declaring tests green.


### CI observation — P10-11

- Workflow run `48127787016` completed with both Go 1.23 jobs marked failed.
- Both job records expose `steps=null` and `logs_url=null`; no compiler or test output is available. This is not a successful verification and does not establish a source-level failure.
