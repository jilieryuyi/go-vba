# Stale queue entries after external cleanup completion

Date: 2026-12-11

## Change

Added `CleanupDependencyToken.IsCompleted()`. The query is synchronized by the registry mutex and treats a token as completed when it has been discharged or is no longer the registered token for its ID.

The Enumerator, Host Lease, and rejected Host transaction cleanup drains now discard queue entries whose token is already complete. They do not invoke the callback again, avoiding duplicate Release/rollback work when an adapter or secondary owner completed the obligation first.

## Regression coverage

Added `TestContextCloseSkipsQueueEntryCompletedByExternalOwner`, table-driven across Enumerator, Host Lease, and Host transaction cleanup. The test executes the callback externally, completes the shared token, then requires Context.Close to drain the stale entry without a second callback invocation. It also validates the final cleanup ledger.

## Commits

- `48419c54e45ae93ec25e2eb4d60e5adfe8a4fa60` — token completion query.
- `46fae4ec419196404de4c9c63335271b8a0f1ba9` — stale queue handling in Close.
- `6ac41954a94e6cd8635fc6c031173fa1909816e3` — regression tests.

No local Go test/race/vet/gofmt execution is available. CI is not considered a pass unless actual test steps and logs are available.
