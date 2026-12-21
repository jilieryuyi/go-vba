# 2026-12-21 — Owned Automation reference transaction cleanup-order audit

## Scope and findings

- Audited `BeginAutomationOwnedReferenceTransaction`, partial-Begin rollback, `Stage`/`StageBatch`, re-staging, cross-family commit coordination, `Commit`/`Rollback`, `detachPrivateOwnersLocked`, and the shared `RetryCleanupStatus` cleanup queue.
- Confirmed transaction-private owners and clone rollback scopes share a stable acquisition-order sequence; batch admission reserves its complete sequence range before provider callbacks run.
- Confirmed commit validates all participating ordinary/owned cells before publication, performs pointer/value publication without callbacks, and runs COM Release only after cell/commit locks are released.
- Confirmed committed cleanup failures are represented distinctly from transaction outcome and remain reachable through the retry queue; rollback/conflict paths detach staged/snapshot owners and retain failed releases.
- Confirmed cleanup batches drain newest-first, restore failed work in acquisition order, deduplicate clone rollback identities, and use non-blocking cleanup serialization for callback re-entry.
- No additional correctness defect was confirmed in this pass; no speculative source change or duplicate test was added.

## Validation / CI

- Main HEAD: `5e438481dc5f7697d0dd79b207bbba0d0760ba80`.
- Push Actions run #27714 (ID `50820669890`) is pending; the Jobs API currently returns an empty list. No runner-backed test, race, Vet, Windows native, or cross-compile result is available.
- Pending/empty-job runs are not passes. Continue source work independently and repair concrete failures once actual job steps/logs are exposed.

## Next

- Continue the adjacent owned-reference transaction audit around concurrent Stage/StageBatch admission, commit/rollback races, and clone rollback handoff; add only a missing invariant regression in the existing transaction test module.
- Keep Linux full/race/Vet and Windows native/Vet/checkptr plus amd64/arm64 cross-compilation open until real runners execute.
