# Recovery gate file hardening

Date: 2026-12-10

## Finding

The cross-process recovery gate was opened with `os.OpenFile(path, O_CREATE|O_RDWR)`. Unlike the lease marker and epoch counter readers, this path followed a final-component symlink and did not reject non-regular filesystem entries before using the descriptor for advisory locking.

A substituted gate path could therefore redirect the lock to an unrelated file, or make the recovery gate operate on an unexpected filesystem object.

## Changes

- Route gate opening through a platform-specific helper.
- Unix-like systems open with `O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC`, then validate the opened descriptor is a regular file before attempting flock.
- Other platforms compare the pre-open `Lstat` identity with the opened descriptor and reject non-regular entries.
- The lock algorithm, per-process semaphore, cross-process advisory lock, cancellation polling, and descriptor lifetime remain unchanged.

- Portable first-time gate creation now uses `O_EXCL`; if another entry wins the path race, the opener retries inspection rather than following it.

## Regression tests

- Linux rejects a symlink gate and does not modify its target.
- Linux rejects a FIFO gate without blocking and does not publish a Lease Marker.
- Portable builds reject a symlink gate and preserve its target.

## Commits

- `5b9ae65` — route gate open through safe helper.
- `90db534` — Unix no-follow gate opener.
- `1c266c2` — portable gate opener.
- `fe137e4` — Linux symlink/FIFO tests.
- `4d2735a` — portable symlink test.
- `8a91972` — make portable first-time gate creation exclusive.

## Validation

GitHub Actions runs are still failing before exposing job steps or logs. No test pass is claimed from those runs.
