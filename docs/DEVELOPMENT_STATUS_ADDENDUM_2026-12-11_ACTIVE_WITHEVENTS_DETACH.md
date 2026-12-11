# Defer class field teardown while WithEvents detach is active — 2026-12-11

## Finding

A concurrent call to `detachWithEvents` does not wait for the active detach pass. It sets `withEventsDetachRetry` and returns. The active pass has already moved its unsubscribe callbacks into a local snapshot, so `withEventsUnsubs` can temporarily be empty while adapter unsubscribe callbacks are still executing.

`finishDisposeUnderGuard` previously treated that empty registry as sufficient to continue releasing Static and field environments. That allowed disposal to race an in-flight adapter cleanup callback.

## Fix

- Snapshot `withEventsDetachActive` under `withEventsMu` alongside pending unsubscribe obligations.
- If a detach pass is still active, return `ErrClassInstanceCleanupPending` without releasing Static or field environments.
- Keep the instance registered and retry disposal after the active pass exits.
- Preserve the existing behavior for completed detach passes that return failed unsubscribe callbacks: failed obligations remain retained for retry, while independent owned environments may still be cleaned up.

## Regression test

Added `TestClassInstanceDisposeWaitsForConcurrentWithEventsDetach`:
- An unsubscribe callback blocks on a channel after entering the active detach pass.
- A concurrent disposal attempt must return cleanup-pending.
- The instance must remain undisposed and retain its field environment while the callback is blocked.
- After the callback returns and detach completes, a disposal retry must finish and release the fields.

## Commits

- `317bd161ebf3bcf5e2a8cc85ac2df3ea90dbd35a`: include active detach in cleanup state.
- `dc05ae2b29c8aa85783e12f73e759b39e3e4acf1`: defer environment teardown while detach is active.
- `5f268103f9a55f2026290f76bf614f2e1db8749f`: add concurrency regression.
- `7b06b9f6cc45c539f9ba3d4b38df09b7e49e1482`: normalize imports.

## Validation

Not executed locally or on GitHub Actions. Recent Actions jobs finish in approximately two seconds with `runner_id=0`, empty runner names, and `steps=[]`; their logs are unavailable. No compile, unit-test, or race-detector success is claimed.

## Next

- Re-check Actions runner assignment after this push.
- Run the focused test under `go test -race ./internal/interpreter -run TestClassInstanceDisposeWaitsForConcurrentWithEventsDetach`.
- Audit other cleanup paths that snapshot an ownership registry into a local variable before invoking callbacks.

## Test adjustment

The earlier stress test may legitimately observe `ErrClassInstanceCleanupPending` when its disposal worker overlaps an active detach pass. Updated the stress test to accept that documented retryable outcome while continuing to fail on unexpected errors.

- `0140e638fb606936dca85ba630b276933ede0d6e`: accept deferred cleanup in the concurrent stress test.
