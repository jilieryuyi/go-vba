# Development addendum — cleanup phase status snapshots

Date: 2026-12-09

## Implementation

Extended the internal teardown diagnostics with an ordered snapshot across all six cleanup phases. Each status includes its phase, blocked flag, and an independent blocker slice.

The blocker collector now avoids double-counting obligations represented both by a dependency token and a queue entry. It reports the token owner as the tracked source and emits a queue blocker only for any untracked legacy remainder. This keeps diagnostics useful during migration from legacy queue-only ownership to token tracking.

## Tests

Added coverage for:
- A tracked Host lease callback being counted once.
- A mixed tracked and legacy queue reporting two distinct sources.
- All six phase statuses appearing in teardown order.
- Transitive blocking from ProcedureFrame to PersistentLValue and later phases.
- Snapshot isolation when a caller mutates a returned blocker slice.
- All statuses becoming ready after the prerequisite token completes.

## Validation

Commits were pushed to main. GitHub Actions must be checked separately; these changes have not been represented as locally tested.

## Follow-up

Use these internal snapshots to improve Close failure reporting without changing existing sentinel error behavior. Consider a public API only when a concrete embedding-host diagnostic contract is defined.
