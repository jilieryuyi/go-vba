# Development status addendum — recovery publisher failure boundaries (2026-12-08)

## Change

Added two regression tests to `host_argument_transaction_recovery_coordinator_test.go`.

### Publisher panic

`TestRecoveryCoordinatorPublisherPanicLeavesRecoverableUnknownDecision` verifies:
- a panic from the Host publication callback is converted into an ordinary error;
- the durable commit decision is retained while the operation transitions to `Unknown`;
- a later recovery can complete the same operation using the stable OperationID.

The Host adapter must still provide idempotent publication because a panic can occur after the external side effect has succeeded but before the callback returns.

### Cancellation after durable Host success

`TestRecoveryCoordinatorCommitsDurableSuccessAfterCallerCancellation` verifies:
- the publisher durably completes the Host operation;
- the caller context is cancelled before the callback returns;
- the coordinator still records `Committed` using the returned durable result token.

This is intentional: cancellation can stop work that has not committed externally, but it must not erase a durable external success.

## CI note

Recent GitHub Actions runs for commits `63e1a704`, `27646594`, and `7d888c02` all failed within seconds, with both jobs reporting failure and no job steps. No diagnostic artifacts were produced. The failure is therefore not yet attributable to Go compilation, formatting, tests, or runner initialization. Do not treat it as a code-test result.

## Commit

- `bdef7572ec2d6f0ba9388a9d37ff27d169260ab4` — test(recovery): cover publisher panic and cancellation after durable success
