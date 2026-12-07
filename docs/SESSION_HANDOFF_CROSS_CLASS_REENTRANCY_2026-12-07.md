# GoVBA session handoff — cross-class cleanup reentrancy — 2026-12-07

## Project invariants

- Repository: `jilieryuyi/go-vba`, branch `main`.
- Implement the VBA language/runtime in Go; do not recreate the user's existing Go Office kernel.
- Office integration is a future adapter layer.
- Continue with substantial implementation and regression coverage; never claim unrun tests passed.

## Latest work

Added `internal/runtime/automation_owned_reference_cross_class_reentrant_cleanup_test.go`.

It covers both callback directions:
- OwnedValue cleanup callback enqueues clone rollback cleanup.
- Clone rollback callback enqueues an OwnedValue through `retainPending`.

Both scenarios assert non-recursive processing, no deadlock, incomplete status while the opposite-class obligation remains, and successful draining on the next retry.

The preceding production change in `automation_owned_reference.go` unifies cleanup sequence numbers across OwnedValue and Clone obligations and processes them in reverse acquisition order.

Commits:
- Unified ordering production change: `8f30b2e51411693d8733b41aa61d97595fcef17a`
- Unified ordering regression: `a41550e839ac01d60b0423a1c482a22897246b14`
- Cross-class reentrancy regression: `dbc7766887dfc96737144e62ee20df2ff189a8d9`
- Devlog: `a8adfff7da5c56c32e81de454ad7f74c89b44888`

## Validation

No local gofmt, compile, unit, race, or vet run was available. Check GitHub Actions: a runner allocation failure (runner_id=0, steps=0) is not a test result.

## Next

1. Add panic-path regression coverage for both owner and clone cleanup callbacks; ensure the scope converts panic to an error and the obligation remains retryable.
2. Test cross-class enqueue plus transient failure in the same callback.
3. Audit sequence map lifecycle for successful, failed, and duplicate obligations.
4. Then propagate transaction cleanup ownership to interpreter call-frame and ByRef argument teardown.
