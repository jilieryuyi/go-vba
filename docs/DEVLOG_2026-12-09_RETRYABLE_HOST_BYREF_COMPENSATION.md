# Retryable Host ByRef compensation

Date: 2026-12-09

## Implementation

Host class ByRef publication now retains failed compensating restores on the class instance instead of only reporting them in the returned error.

- Added exported `HostByRefWritebackError`, preserving the commit error and compensation errors through multi-error unwrapping. It reports the failing argument and the number of retained restores.
- Added `PendingHostByRefCompensations` for non-mutating recovery-queue inspection.
- Added `RetryHostByRefCompensation`, which retries retained original-value writes in reverse-publication order.
- Host callbacks execute without the recovery mutex held. A guard prevents concurrent retry passes; the guard is released even if a callback panics.
- Failed retry entries remain queued; successful entries are removed. Entries added by another invocation while a retry pass runs are preserved.
- Recovery remains callable after class-instance disposal because it operates only on retained Host references and original snapshots.

## Regression

Added `TestHostClassByRefFailedCompensationCanBeRetried`. The first caller destination commits, the second destination rejects commit, and the first destination rejects its initial restore once. The test verifies:

1. both commit and restore causes remain discoverable with `errors.Is`;
2. `errors.As` identifies `HostByRefWritebackError`;
3. one failed restore is retained;
4. an explicit retry restores the original value and clears the queue; and
5. the second destination remains at its original value.

## Contract boundary

This is an explicit best-effort recovery mechanism, not an atomic transaction. Until retained restores succeed, caller storage may remain partially published. Adapters should inspect the typed error and pending count, surface the recovery state, and retry only when the Host destination is safe to write. A process crash still loses the in-memory recovery queue; durable recovery is not claimed.

## Verification

The implementation and regression are committed, but no Go test output is available from this workflow. CI must execute `gofmt`, `go test ./...`, and `go vet ./...` on an allocated Go 1.23 runner before this work is marked verified.
