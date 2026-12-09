# Context.Close concurrent admission stress — 2026-12-10

## Change

Expanded `TestConcurrentContextCloseHasSingleTeardownOwner` in
`internal/interpreter/context_close_concurrent_admission_test.go`.

The regression now holds the owning `Close` call inside a retained Host
transaction-cleanup callback while 32 independent goroutines attempt to enter
`Close`. It asserts:

- exactly one caller owns the teardown pass;
- every contender returns `ErrEvaluationContextCloseReentrant`;
- the context publishes `closing=true, closed=false` while cleanup is active;
- the retained callback executes exactly once;
- successful completion publishes `closing=false, closed=true`;
- a subsequent `Close` is an idempotent no-op and does not replay cleanup.

The test uses an explicit start barrier and bounded waits so the competing
calls are exercised while the teardown owner is known to be inside the callback.

## Validation

- Commit: `3bde66f165a9a25c25d9fc97eb2c43af6c1f8e32`.
- No commit-specific GitHub Actions run was visible at the time this note was
  written.
- No local Go test execution is claimed.
- Earlier workflow runs have repeatedly reported failed jobs with
  `steps=null`, `logs_url=null`, and unavailable log blobs. Those results do
  not establish a source-level failure or a passing test.

## Next work

1. Run the focused test under `go test -race ./internal/interpreter -run
   TestConcurrentContextCloseHasSingleTeardownOwner -count=50`.
2. Run the full Linux suite and the Windows native Automation suite when a
   runner provides usable logs.
3. Audit every public cleanup-registration path against the Close admission
   boundary. In particular, determine whether a producer can pass its
   `closeActive` check and append a new obligation after Close has detached
   the corresponding queue. Preserve the documented serialized-lifecycle
   contract; do not imply that arbitrary concurrent EvaluationContext use is
   supported.
4. Add a focused handoff regression before changing synchronization or lock
   ordering.
