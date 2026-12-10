# Development log — Applying receipt after Host commit process crash

Date: 2026-12-11

## Scope

Added `TestApplyingReceiptProcessCrashAfterHostCommitRecoversWithoutReplay`.

The child process writes a durable-looking `Applying` receipt, simulates a successful Host-side state change, and exits before publishing `Applied`. The parent opens a fresh receipt-store handle and invokes the real mutation reconciliation executor with an adapter that reads the Host state from the shared file.

The regression test asserts that recovery:

- observes `ExpectedAfter` from the Host boundary;
- promotes the existing receipt to `Applied`;
- does not call `ApplyMutation` a second time;
- leaves the terminal receipt readable after another store reopen.

The adapter deliberately errors if recovery attempts an apply, making an unsafe replay fail loudly.

## Commits

- `ed9ac12` — initial subprocess crash/reopen regression test.
- `23e371b` — tighten the test adapter so any unexpected replay fails.

## Validation

The test is committed. A successful Go test execution has not yet been established; check the associated GitHub Actions run and actual runner steps before reporting a pass.

## Boundary

This test covers the case where Host state has reached `ExpectedAfter` while the receipt remains `Applying`. If Host state remains `ExpectedBefore`, retry safety still depends on the adapter's atomic compare-and-apply and durable idempotency contract. A third observed state must remain a conflict and must not be overwritten automatically.
