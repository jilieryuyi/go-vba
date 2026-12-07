# 2026-12-08 — Invalid clone Release panic and multi-obligation rollback

## Findings

A review of all cleanup branches in `cloneOwnedAutomationValue` found one remaining direct native cleanup call: when a provider returned a clone object that implemented `Close` but did not implement `AutomationOwnedObjectReference`, the invalid clone was released by calling `Close` directly. Unlike the other rollback branches, a panic there escaped the local cleanup boundary and could bypass the retryable cleanup result.

## Changes

- Route invalid cloned-object cleanup through `runAutomationResourceCleanup`.
- Preserve `ErrAutomationResourceCleanupPanicked` and an error-valued panic cause in the returned `AutomationCloneError`.
- Keep the invalid clone's cleanup callback in `AutomationResourceScope` so it can be retried.
- Add regression coverage for an invalid clone whose first Release panics.
- Add a multi-obligation regression: two earlier acquired references both panic during rollback after a later clone panic. Assert both callbacks are attempted in reverse acquisition order, both failures remain discoverable, retry order is preserved, and successful cleanup is idempotent.

## Tests added

- `TestCloneOwnedAutomationValueRetainsPanicClosingInvalidCloneForRetry`
- `TestCloneOwnedAutomationValueAttemptsEveryRollbackReleasePanicAndRetriesInReverseOrder`

## Commits

- Production fix: `876c55601cdf0aa2fa2ee498165e8d0cf4473c07`
- Invalid-clone regression: `292294280abaaa3d7be6f570effbb9c5e1609146`
- Multiple rollback panic regression: `94b34e53dc4a0e26672865f21f2d70d47f354eba`

## Verification

No local Go toolchain was executed. GitHub Actions run `47866648725` reported failure for both Go and Windows native Automation jobs, but the job records contain no steps and no log URLs. This does not establish a source compilation or test failure. Do not mark execution validation complete.
