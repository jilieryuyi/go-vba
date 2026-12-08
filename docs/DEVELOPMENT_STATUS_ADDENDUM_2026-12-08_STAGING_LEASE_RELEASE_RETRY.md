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
