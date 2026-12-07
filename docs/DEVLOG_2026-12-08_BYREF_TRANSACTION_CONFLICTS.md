# 2026-12-08 — ByRef transaction conflict terminality

## Implementation

- Native dispatch ByRef sync retains a failed owned transaction in the pending-cleanup slot, ensuring cleanup obligations remain reachable after commit conflict.
- Distinguishes AutomationOwnedReferenceCommitCleanupError (publication completed) from a version conflict (publication did not complete).
- Stores terminal conflict state on NativeAutomationDispatchParameters. Repeated SyncByReferences returns the original conflict and cannot refresh a snapshot to replay stale native values over a concurrent runtime mutation.
- Ordinary transaction handles are discarded after commit failure; the invocation-level terminal error prevents unsafe retry against a fresh snapshot.
- Extended the ordinary-cell version conflict regression to call SyncByReferences twice and verify the same conflict remains terminal.

## Limitation

Owned and ordinary cells still commit through independent transaction families. This change prevents stale replay but does not make cross-family publication atomic. A unified prepare/validate/publish protocol remains required.

## Commits

- bc6a757eb2d6c3c371fd7964b0d8752d578beca2
- 203346748611fc4a54a31cce4225326f1d0ee47e
- 851cb3ce6d8c678c67905ab45ec7a8a773817b70

## Validation

Not executed. Windows native tests and gofmt remain pending a functioning runner.
