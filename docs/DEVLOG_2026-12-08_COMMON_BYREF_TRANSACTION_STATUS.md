# 2026-12-08 — Common Automation ByRef transaction status

## Change

Introduced `AutomationByRefTransactionOutcome` and `AutomationByRefTransactionStatus` as a shared lifecycle vocabulary for ordinary and ownership-aware Automation ByRef transactions.

Both transaction types now expose `Status()` with the same outcome values: active, committed, rolled back, and conflicted. The status also reports cleanup completion separately from publication outcome. For ordinary reference transactions, terminal outcomes are cleanup-complete because they do not own external COM resources. For owned transactions, the existing lifecycle status is mapped without losing pending Release obligations.

The mixed ordinary/owned coordinator now records the ordinary transaction's terminal outcome when it commits or detects a conflict, so callers do not observe an incorrectly unknown status after coordinated completion.

## Tests

- `TestAutomationReferenceTransactionStatusTracksTerminalOutcome` covers ordinary active, committed, rolled-back, and conflicted states.
- `TestAutomationMixedByRefTransactionsExposeCommonStatus` verifies both transaction families expose the same status contract across a successful mixed commit.
- Existing mixed conflict tests continue to verify cross-family all-or-nothing publication.

## Compatibility

Existing `AutomationOwnedReferenceTransaction.LifecycleStatus()` remains available. The new `Status()` API is additive and does not change the existing commit, rollback, or cleanup retry behavior.

## Validation

Changes were committed to `main`. Local Go formatting and test execution were not available in this session; GitHub Actions is the required verification gate. No passing test result is claimed here.
