# Development log — Applying receipt crash before Host commit

Date: 2026-12-11

## Scope

Extended `host_argument_transaction_mutation_executor_process_crash_test.go` with `TestApplyingReceiptProcessCrashBeforeHostCommitRetriesFromExpectedBefore`.

The child process leaves a durable `Applying` receipt and exits while the Host state remains at `ExpectedBefore`. A fresh process reopens the receipt store and reconciles through an adapter that:
- freshly observes Host state;
- performs a compare-and-apply check against `ExpectedBefore`;
- writes the new state only after the comparison succeeds.

The test asserts one conditional retry, a terminal `Applied` receipt, and Host state at `ExpectedAfter`.

Together with `TestApplyingReceiptProcessCrashAfterHostCommitRecoversWithoutReplay`, the subprocess suite now exercises both sides of the ambiguous Applying window:
- Host already at ExpectedAfter: record Applied without replay.
- Host still at ExpectedBefore: retry through conditional apply.

Existing executor tests cover a third observed state becoming terminal Conflict without an automatic overwrite.

## Commit

- `716986f` — `test: cover applying receipt crash before host commit`

## Validation

Committed regression coverage; successful Go test execution is not yet confirmed. GitHub Actions must be checked for runner execution and logs before claiming a pass.
