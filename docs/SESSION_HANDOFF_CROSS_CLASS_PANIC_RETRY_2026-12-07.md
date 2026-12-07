# GoVBA session handoff — cross-class panic recovery — 2026-12-07

## Project invariants

- Repository: `jilieryuyi/go-vba`, branch `main`.
- Build the VBA interpreter/runtime in Go; do not duplicate the user's existing Go Office kernel.
- Office integration remains a future adapter layer.
- Prefer substantial, tested batches. Never claim tests passed unless they actually ran.

## Latest changes

Cross-class reentrant cleanup coverage:
- `dbc7766887dfc96737144e62ee20df2ff189a8d9`

Cross-class panic/retry coverage:
- `ab62d0105d2890280707f4523d9fca71a9298354`
- Devlog: `d31606643609320d06d39d0e58d04df9f9a728c1`

The new panic tests cover:
1. Owner cleanup callback enqueues clone cleanup and panics.
2. Clone cleanup callback enqueues an owner and panics.

They assert panic classification and cause preservation, both cleanup obligations remain queued, retry follows the shared LIFO acquisition order, and successfully released resources are not released twice.

The existing resource-scope implementation converts callback panics to `ErrAutomationResourceCleanupPanicked`; the transaction retry mechanism retains failed owner and clone obligations. No production change was necessary for these cases.

## Validation

No local Go toolchain execution was available. Inspect GitHub Actions job runner IDs and step counts. A run with `runner_id=0` and no steps is an infrastructure allocation failure, not a test result.

## Next work

1. Add a combined stress/regression case with multiple interleaved owner/clone obligations, duplicate clone enqueue, transient errors, panic, and reentrant status calls.
2. Review ordering-map cleanup for success, failure, and callback-created work; add assertions for map cardinality where appropriate.
3. Inspect transaction Commit/Rollback state transitions under cleanup panic and repeated RetryCleanupStatus.
4. Continue toward interpreter call-frame ownership and ByRef argument teardown once the lifecycle invariants are stable.
