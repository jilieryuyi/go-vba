# 2026-12-08 — Synchronize class termination lifecycle state

## Change

The `terminating` flag was read by `ensureAlive` and `RetainObjectReference` while disposal wrote it outside the reference-state mutex. That allowed unsynchronized access when host calls and teardown overlapped.

Updated the lifecycle access discipline:
- `ensureAlive` snapshots `disposed` and `terminating` under `referenceMu`.
- `finishDisposeUnderGuard` clears `terminating` under `referenceMu`.
- `dispose` sets `terminating` under `referenceMu`.
- `RetainObjectReference` already reads the flag while holding the same mutex.

Added:
- `TestClassInstanceRejectsRetainAndReleaseDuringDisposal`
- `TestClassInstanceTerminationStateIsReadUnderLifecycleLock`

The first checks the disposal guard's externally visible behavior and retry after the guard clears. The second stresses concurrent reads and writes of the termination flag; it is intended to be run under the Go race detector.

## Commits

- `684a3cc1377058d2f426f1ae14902f847eeafde1` — synchronize lifecycle flag access
- `cfe4aeb5a614d89b31e26c3d1c4575ec0f05181b` — disposal guard regression
- `59a5235f146d82647e6fda5d3df16b303befc091` — concurrent termination-state regression

## Verification

No local tests, gofmt, race detector, or vet were run. CI status is checked separately; no passing result is claimed.
