# Devlog — Environment-attached LValue snapshot token handoff

Date: 2026-12-09

## Current boundary

The Context teardown path now tracks fallback LValue snapshots with stable
`context:lvalue-snapshot` dependency tokens. A failed release retains the
same Variant graph and token for the next `EvaluationContext.Close` retry.
The Context LValue phase and overall teardown predicate both account for
those tokens.

Environment-owned indexed LValue snapshots still use the Environment's
`lvalueCleanup []runtime.Variant` retry queue. The containing Environment
already has a stable Context token while `closeTrackedEnvironment` is active,
so its parent scope is protected. That is an owner-liveness guarantee, not
per-snapshot ownership: individual LValue cleanup entries do not yet have
their own dependency identity or an explicit handoff to Context.

## Next implementation slice

1. Replace the Environment's bare LValue cleanup entries with tracked entries
   that retain the exact Variant graph and a stable cleanup token.
2. Register each token at the point where a persistent snapshot is attached to
   an Environment. Keep registration idempotent for a snapshot that is
   re-encountered during a failed setup/rollback path.
3. During Environment.Close, detach the active LValue batch before invoking
   releases, preserve reverse acquisition order, and retain the original
   entry/token when release fails or panics.
4. Complete a snapshot token only after its object-reference release succeeds.
   A failed Environment.Close must leave both the Environment token and every
   failed snapshot token outstanding.
5. If an Environment cannot be retried by its original owner (for example,
   teardown callback reentrancy hands the obligation back to Context), transfer
   the same token rather than registering a second obligation or completing
   the original token early.
6. Keep the existing Frame-before-LValue and Environment ancestor barriers
   until token-aware failure, retry, reentrancy, and independent-branch tests
   prove equivalent ordering.

## Required regression coverage

- Multiple snapshots: one succeeds and one fails; only the failed snapshot
  retains its token, and the retry releases that exact Variant graph.
- Reentrant Release: a callback registers another snapshot while Close is
  processing a detached batch; the newly registered entry is not overwritten
  or consumed in the current batch.
- Panic containment: a panicking Release is treated as a failed release and
  preserves the same entry/token for retry.
- Parent dependency: the parent Environment is not released while any child
  snapshot token remains outstanding, even if the child Environment's other
  cells have already been released.
- Handoff: a callback transfers cleanup ownership to Context without changing
  token identity or outstanding-token count.
- Retry convergence: successful retry completes each token exactly once and
  permits dependent Frame/Environment teardown to continue.

## Validation boundary

This devlog records the inspected ownership boundary and the next implementation
contract. It does not claim that Environment-attached snapshots are tokenized,
that the full teardown dependency graph is complete, or that Go tests passed.
Run focused Environment/LValue cleanup tests first, then the full suite, race,
vet, gofmt, and Windows Automation validation when an executable Go test
environment is available.
