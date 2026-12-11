# Concurrent Context.Close serialization regression (2026-12-11)

## Change

Added `TestEvaluationContextConcurrentCloseRejectsSecondTeardownPass`. The first Close is held inside a Host lease cleanup callback while a second goroutine invokes Close. The second invocation must return `ErrEvaluationContextCloseReentrant`; after releasing the first callback, the original teardown must finish, execute the callback exactly once, and leave `closeActive` cleared.

This complements the existing same-goroutine callback reentrancy test by covering independent concurrent callers and guarding against duplicate cleanup callback execution.

## Commit

- c63bc689419cbfd29247067776d6264d670f5491 — concurrent Close serialization regression.

## Validation

Not executed locally. GitHub Actions has repeatedly reported failed jobs without step summaries or accessible logs, so no compilation or test pass is claimed.

## Next

- Run focused lifecycle tests under `-race` and the full Go 1.23 suite once CI logs/runners are available.
- Continue checking that retryable Close does not admit duplicate cleanup ownership transfers from concurrent callbacks.
