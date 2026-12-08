# Development status addendum — retryable staging writer lease release (2026-12-08)

## Change

- [x] Keep the final same-process staging writer lease entry registered until marker verification, removal, and directory synchronization complete.
- [x] Preserve the final lease reference when marker inspection, ownership verification, removal, or directory synchronization fails, allowing the caller to retry cleanup.
- [x] Remove the in-process lease entry only after cleanup is complete, or when the marker is already absent.
- [x] Add a regression that replaces the marker to force the first release to fail, restores the owned marker, retries release, verifies marker removal, and proves a new lease can be acquired.

Files:
- `host_argument_transaction_staging_writer_lease.go`
- `host_argument_transaction_staging_writer_lease_test.go`

Commits:
- `ba835e8dc724cadbbb10db35e6c2cb8b5a7e917b` — retain the final lease entry after cleanup failure.
- `5718f95041b0792254a4017f2e7748a772f9b0b9` — add retry regression coverage.

## Validation

- [ ] Run gofmt.
- [ ] Run focused staging writer lease tests.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 native Automation tests.

The workflow for commit `5718f95041b0792254a4017f2e7748a772f9b0b9` was queued at the time this addendum was written. Earlier Actions failures had `runner_id=0` and no executed steps; they are infrastructure startup failures, not evidence of a source-level test failure or a passing test suite.

## Follow-up — retry after the original Save caller has returned

The first retry fix exposed a second lifecycle case: `Save` owns the lease only through a deferred release, so after a failed final release the original stack frame may no longer be available to retry it. The lease registry now retains a zero-reference pending-cleanup entry. A later acquire completes marker verification/removal/directory sync before creating a replacement marker.

- [x] Mark failed final releases as pending cleanup without dropping the registry entry.
- [x] Retry pending cleanup during a later acquire before granting a new lease.
- [x] Add regression coverage for reacquire-driven cleanup and replacement marker publication.

Additional commits:
- `8f122e9220332e555b89067205273eb6692fd087` — recover pending cleanup on reacquire.
- `68f0f5713c143aaa13157b2459c10be84c835f3c` — add reacquire regression.

Validation remains pending until Actions jobs allocate runners and execute steps.

## Cross-store audit — WAL writer lease

The same final-release ordering defect existed in the WAL writer lease manager. The last WAL handle previously removed its in-process registry entry before verifying and durably removing the marker. If cleanup failed, the manager could no longer recover the pending state.

- [x] Retain a zero-reference WAL lease entry when final marker cleanup fails.
- [x] On a later WAL open, finish pending marker cleanup before publishing a replacement lease.
- [x] Add a regression that forces final Close cleanup to fail, restores the owned marker, and verifies a subsequent Open publishes a fresh lease.

Additional commits:
- `a1e416fd4529018981b0ce3cbfabd4284df2ba22` — make WAL writer lease cleanup recoverable.
- `3d061bd2cd741c3fb1f8d327288b025ce62b6dc3` — add WAL reopen recovery regression.

This change does not relax the fail-closed cross-process policy: an unverified crash-left marker still requires explicit operator verification and stale-marker cleanup. Platform CI and race validation remain pending.

## Durability follow-up — retry directory synchronization

A further review found that a retry could observe an already-absent marker after a prior unlink succeeded but its directory sync failed. Both staging and WAL lease cleanup now sync the containing directory even when the marker is already absent. This prevents the retry path from treating an unconfirmed directory-entry deletion as durable.

- [x] Retry parent-directory synchronization for an already-absent staging marker.
- [x] Retry parent-directory synchronization for an already-absent WAL marker.

Commits:
- `b41f06508b50d0390ddb565ce1cf4c1d69e9da95`
- `6d3808cdb810703c80783eec112d37dca7727eb2`
