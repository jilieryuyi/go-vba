# WithEvents operations revalidate liveness under serialization locks

## Finding

A class member setter can pass its initial `ensureAlive` check and then wait for `withEventsMu` behind another WithEvents rebind. If disposal starts while it is queued, the old code could still begin the queued rebind before `detachWithEvents` acquired the same lock. Similarly, event listener registration performed an optimistic liveness check before acquiring `eventMu`.

## Change

- `bindWithEvents` now rechecks instance liveness after acquiring `withEventsMu`. A queued rebind therefore cannot start after disposal has already entered its guarded phase.
- `SubscribeEvent` rechecks liveness after acquiring `eventMu`, immediately before listener registration.
- Added a regression test asserting that a WithEvents rebind rejected during disposal does not advance the source generation or install subscriptions.

These checks establish a clear linearization point at the serialization lock: work that acquired the lock and passed the liveness check before disposal may finish; queued work that observes disposal is rejected.

## Validation

The changes are committed but have not been executed in this environment. GitHub Actions has continued to fail before assigning a runner, so no passing Go test or race-detector result is claimed. Run `go test ./...` and `go test -race ./...` when a runner is available.
