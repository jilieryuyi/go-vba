# Host ByRef Stage failure diagnostics and multi-argument atomicity

## Scope

This increment focuses on the transactional Host ByRef path before Commit. It does not alter the Office kernel boundary or implement Office storage itself.

## Coverage added

### Stage error plus cleanup failures

`TestHostTransactionStageFailurePreservesArgumentAndCleanupDiagnostics` makes the Host transaction adapter return a Stage error while Rollback and Close also fail. It checks:

- The Stage error remains the structured `PrimaryError`.
- The error identifies ByRef argument 1.
- Rollback and Close failures remain individually discoverable.
- Commit is not attempted and the original Host value remains unchanged.

### Later argument Stage failure

The atomic transaction test coordinator now supports `stageErrAt` and counts Stage calls, allowing a deterministic failure on a specific argument.

`TestHostTransactionSecondByRefStageFailureReportsParameterAndDiscardsEarlierStage` stages argument 1, rejects argument 2, and verifies neither value is published. The structured outcome identifies argument 2 and retains Rollback/Close failures.

## Commits

- `3c43087133ae1c9757bd7db0dbe78b920b8fc390`
- `cb14d258775ab9a8ecd750a1a0f4885147f53ec9`
- `ab5b5a5f8d97c528a8583fa545c4b1186b7293a2`

## Validation

No local Go test execution is confirmed. CI results must be inspected for actual runner steps/logs before claiming success.

## Assertion hardening

The new structured-outcome tests explicitly fail if `PrimaryError` is nil before inspecting its message, avoiding a secondary panic that could obscure the actual regression. Commit: `0f8070ed70eed035398901c6ec94d6cdd2e789c7`.
