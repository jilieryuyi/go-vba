# Development status addendum — 2026-12-11 stale cleanup and receipt publication race

## Change

Added `TestVerifiedStaleLeaseCleanupWaitsForInFlightReceiptPublication`.

The test keeps the fenced receipt publication callback in flight while verified stale-marker cleanup is started. It checks that cleanup does not finish during the callback, then verifies publication completes first, cleanup removes the marker, and the former owner is rejected on a subsequent publication attempt. The lease object's later `Release` is also checked for safe idempotent completion after marker cleanup.

This exercises the shared per-operation recovery gate across all three ownership transitions now covered by tests:

- competing receipt publishers;
- receipt publication versus normal lease release;
- receipt publication versus explicitly verified stale-marker cleanup.

## Commit

- `5b5d26897e67d00b8b36e1f22443455b4b865cc0` — add stale-cleanup/publication race regression.

## Validation

The change is committed to `main`. GitHub Actions runner allocation has repeatedly failed before executing steps (`runner_id=0`, zero steps). No test, compile, or race-detector pass is claimed.

## Next

Review durable removal semantics around `os.Remove` followed by directory synchronization failure. In particular, make retry behavior explicit when the marker is already absent but the prior removal's directory entry durability was not confirmed.
