# Concurrent WithEvents rollback publication coverage — 2026-12-11

## Scope

Reviewed the detach/rollback ownership handoff in `internal/interpreter/events.go`. When a detach pass has already taken its snapshot, a later rollback failure publishes new unsubscribe obligations under `withEventsMu` + `eventMu`, observes the closed event gate, and requests another detach pass. If a detach pass is already active, that request is coalesced through `withEventsDetachRetry`.

The existing suite covered one late rollback publication. This addendum records a broader concurrency regression for multiple simultaneous publishers.

## Regression test

Added `TestConcurrentRollbackPublicationsAreAllRetriedByActiveDetach` in `internal/interpreter/events_detach_retry_test.go`.

- Blocks the active detach pass inside an initial unsubscribe callback, after its snapshot has been taken.
- Launches 24 concurrent rollback operations.
- Each rollback cleanup fails once and publishes its own retained unsubscribe obligation.
- Each publisher requests detach while the original pass is still active.
- Releases the original callback and verifies that the active pass consumes every published obligation.
- Verifies each late cleanup runs exactly twice (initial failed attempt + retry) and no obligations remain.

Counters use atomics; synchronization uses channels and a WaitGroup. The test has bounded waits around the blocked callback and final detach completion.

## Commit

- `a08f7737acc4ee6f5f43b1ff5abcccd65efc56bd`: add concurrent publication regression.
- `fa9e8e22f654fe8fa151a05a2ae7b8c18e5ea81d`: add timeout import.

## Validation

Not executed locally or by a functioning GitHub Actions runner. Recent workflow jobs still complete with runner ID 0 and no steps; no test pass or race-clean claim is made.

## Next

- Inspect latest workflow job metadata.
- Run `go test -race ./internal/interpreter -run 'TestConcurrentRollbackPublicationsAreAllRetriedByActiveDetach|TestConcurrentRollbackAfterDetachSnapshotDoesNotStrandCleanup'` when a runner is available.
- Continue auditing event cleanup ownership transfers across Context.Close and Class_Terminate.
