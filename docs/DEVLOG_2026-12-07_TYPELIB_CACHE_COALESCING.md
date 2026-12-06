# Type Library cache load coalescing

Date: 2026-12-07

## Problem

`CachingProvider` protected cache publication and returned defensive snapshots, but simultaneous misses for the same library could all call the underlying provider. A slow Automation metadata provider could therefore perform duplicate loads and allocate multiple equivalent snapshots during a burst.

## Change

- Added an in-flight load registry keyed by canonical Type Library identity.
- Callers in the same cache generation now join one source load and receive independent clones of its validated result.
- Waiters may cancel their own wait without canceling the leader's source request.
- `Invalidate` and `Clear` continue to fence stale publication. A request after invalidation does not join an older generation's flight; an older flight cannot overwrite the newer cache generation.
- Provider errors, invalid snapshots, and leader-context cancellation are shared with current waiters but are not cached.
- Added a deterministic concurrency regression that waits until all 15 followers have joined the blocked leader before releasing it, and checks that the source is called exactly once.
- Added a waiter-cancellation regression: canceling one follower returns `context.Canceled` to that caller without canceling the leader or preventing successful cache publication.

## Validation

- Source and test changes were committed to `main`.
- Not execution-verified in this session. The repository's recent Actions runs have repeatedly failed before runner allocation or exposed empty job-step lists. No `go test ./...`, race, vet, or Windows Automation pass is claimed.

## Follow-up

- Verify with a functioning Go 1.23 runner, including `go test -race ./...`.
- Consider adding leader-cancellation and invalidation-during-multiple-generation stress tests.
- Consider bounded cache capacity/eviction only after profiling shows an actual need; the current change intentionally preserves explicit `Invalidate`/`Clear` lifecycle semantics.
