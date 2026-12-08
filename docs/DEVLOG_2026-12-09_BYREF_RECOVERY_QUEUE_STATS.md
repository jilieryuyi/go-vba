# P10-10 — Recovery Queue statistics and snapshot synchronization

Date: 2026-12-09

## Changes

- Added `HostByRefCompensationQueueStats`, a point-in-time summary with total, pending, retrying, failed, recovery-lease-supported, recovery-lease-held, restore-completed, and failure-kind counters.
- Exposed the summary through the public `HostByRefRecoveryManager` capability and the `govba.HostByRefCompensationQueueStats` alias.
- The stats method takes `byRefRecoveryMu` once and never invokes adapter callbacks or exposes retained references.
- Audited retry's access to snapshot-visible lease and restore state. Retry now copies `restoreCompleted`, recovery lease, and release callback while holding the mutex; updates to the release callback and restore-completed flag remain under the same mutex. Host callbacks continue to run outside the lock.
- Deliberately did not add a task-cancel API: removing a pending restore can abandon a required backing-store compensation, and releasing a held lease without completing the restore is unsafe. A future administrative abandonment API needs an explicit, separately named unsafe contract and audit trail.

## Tests

- Added `TestHostByRefCompensationQueueStats` for all queue-state counters, lease counters, failure classifications, and empty queues.
- Existing lease-acquisition and release-retry tests continue to exercise lifecycle behavior; task snapshot tests cover release-pending visibility.

## Commits

- Stats implementation: `cb15229`
- Public API: `bbb38c0`
- Stats regression test: `093b48c`, fixture correction `a0f8789`
- Snapshot/retry synchronization: `848cf15`

## Verification

Workflow lookup and local Go test execution are still required. Do not treat the changes as verified until CI provides usable test logs.


### CI observation — P10-10

- Workflow run `48126916159` for test commit `848cf15df8990b41f908167b286361f8ed1f8d81` reports both Go 1.23 jobs failed.
- Both job records returned `steps=null` and `logs_url=null`; there is no compiler or test output to diagnose. This is not a passing verification and does not establish a source-level failure.
