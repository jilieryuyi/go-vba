# Recovery lease release integrity

## Defect

The file-backed recovery lease's `Release` treated any missing owner marker as a successful retry after syncing the directory. That is valid only when the same lease instance previously unlinked its marker and the directory sync failed. If the marker disappeared before the first `Release`, silently accepting it concealed unexpected ownership loss.

## Change

- Track `removalPending` on the lease instance.
- Set it only after this instance successfully unlinks its exact owner marker.
- If the marker is absent before this instance unlinks it, return the stale-epoch error rather than claiming successful release.
- Preserve retry behavior after an unlink succeeded but directory sync failed.

## Regression coverage

Added a test that externally removes the marker before Release, verifies a stale-epoch error, restores the exact owner marker, and verifies Release remains retryable.

## Validation

Changes and regression test are committed. No local Go test execution is claimed.
