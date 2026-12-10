# Development log — Crash-test durability and validation follow-up

Date: 2026-12-11

## Changes

- Added the missing `errors` import required by the process-backed adapter's intentional failure path.
- Updated both subprocess crash scenarios to initialize the shared Host-state file through a helper that calls `File.Sync()`.
- Updated the simulated Host commit and retry adapter to sync the state file before returning, so the test does not equate a successful buffered write with durable state.
- Kept the test's scope explicit: this models process termination after a file-backed Host state transition; it is not a power-loss test and does not claim directory-entry durability.

## Commits

- `d1addd4` — initial Host-state sync helper and attempted import correction.
- `905184c` — ensure the required `errors` import is present.
- `eefd737` — sync initial Host state in both subprocess scenarios.

## Validation status

- GitHub Actions runs continue to report completed failures, but job metadata contains no runner, steps, or downloadable logs; the artifact list is empty. The log endpoint reports `BlobNotFound`.
- A local checkout/test attempt could not run because the execution environment cannot resolve `github.com`.
- Therefore no Go test, gofmt, race-detector, or vet pass is claimed. The CI infrastructure/log visibility issue remains an unresolved validation blocker.
