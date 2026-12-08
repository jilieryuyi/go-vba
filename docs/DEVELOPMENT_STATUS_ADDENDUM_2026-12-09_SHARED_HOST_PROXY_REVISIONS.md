# Development status addendum — shared revisions for reconstructed Host members

Date: 2026-12-09

## Change

Host member proxy cells reconstructed independently for the same stable storage identity now share one atomic Revision counter within an EvaluationContext.

Implementation:
- `EvaluationContext.sharedProxyRevision` maintains the identity-to-counter registry under a mutex.
- `variable.revisionCounter` selects the shared proxy counter or the embedded counter for ordinary Environment variables.
- `hostMemberCell` attaches reconstructed Host member cells to the shared counter.
- Dispatch-reference snapshot/version reads use the same counter selection path.
- The registry is scoped to one EvaluationContext; independent interpreter sessions do not share counters.

Regression coverage extends `TestResolveLValueReconstructedHostMemberCellsShareStorageIdentity`:
- A write through one reconstructed cell advances the other cell's observed revision.
- A write through the reconstructed cell advances both observations again.
- A different member on the same receiver retains an independent revision.

## Scope and remaining work

This change currently covers the simple Host member proxy created by `hostMemberCell`. It does not yet unify revisions for every indexed/default/registered external property proxy, nor does it define a Host-side revision contract across multiple EvaluationContext instances. Those are separate follow-up tasks; this addendum does not claim complete proxy revision unification.

## Commits

- `c8fdc966` — context-scoped shared revision registry
- `239a9392` — variable revision counter abstraction
- `5a5470ec` — Host member proxy integration
- `42cc3bb7` — dispatch-reference version reads
- `811338e0` — shared revision regression coverage
- `cb327cee` — test import correction

## Verification

Changes are committed to `main`. No local Go test, race detector, vet, or Windows Automation result is available in this session. CI must be checked separately; no test pass is claimed.
