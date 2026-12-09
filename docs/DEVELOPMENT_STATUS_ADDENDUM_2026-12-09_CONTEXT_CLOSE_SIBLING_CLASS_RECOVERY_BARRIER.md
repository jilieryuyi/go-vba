# Development status addendum — sibling class teardown barrier

Date: 2026-12-09

## Coverage added

- [x] Real class instances constructed in a known order.
- [x] Reverse construction-order Class_Terminate.
- [x] Independent siblings dispose despite one recovery-blocked instance.
- [x] Blocked instance remains registered.
- [x] Dependent module Environment remains alive.
- [x] Recovery lease retry does not repeat Host write or acquisition.
- [x] Class_Terminate callbacks are not replayed on later Close.
- [x] Final Context.Close succeeds after the retained lease is released.

Test: `TestContextCloseDisposesIndependentClassSiblingsAroundRecoveryBlockedInstance`.

Commit: `7004d61`.

Validation is pending; this is committed test coverage, not a passing test result. Production runtime code unchanged.
