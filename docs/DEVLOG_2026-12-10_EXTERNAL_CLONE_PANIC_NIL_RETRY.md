# Development log — external clone lease retry hardening

Date: 2026-12-10

## Change

Continued the external interface cleanup audit.

1. `externalInterfaceCloneLease.Close` now tracks callback completion separately from the recovered panic payload. This guarantees that an incomplete callback restores `closing=false` even for `panic(nil)` when `GODEBUG=panicnil=1`; the original panic is re-propagated.
2. Added a regression for a Host `Close` callback returning an ordinary error, proving the lease remains retryable and becomes idempotently closed only after a successful retry.
3. Added a `panic(nil)` regression that verifies the lease can be retried after the panic. The test detects panic using a completion flag, so it also works under the legacy panicnil mode.

The existing concurrent/reentrant tests remain in place: external callbacks run without the lease mutex, and concurrent or same-lease reentrant release receives `runtime.ErrObjectReferenceReleaseInProgress`.

## Commits

- `94b39ee7` — restore clone lease after nil panic.
- `429bcf08` — cover Host Close error retry.
- `0dcff47f` — cover panic(nil) retry.
- `5b719c4d` — make panic(nil) test compatible with GODEBUG panicnil mode.

## Validation

No local Go test, gofmt, race, vet, or Windows Automation result is claimed. GitHub Actions in the recent runs has failed before runner initialization (jobs report zero steps and runner_id=0); that is infrastructure evidence, not a source test result.

## Next

Continue auditing ownership boundaries. In particular, review the handoff between projected external interface references, token-aware Host owners, and Context/Environment teardown. Avoid broad refactors until the per-lease retry and reentrancy contracts are verified.
