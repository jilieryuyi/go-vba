# Host lease LIFO retry and EvaluationContext Close reentrancy

Date: 2026-12-07

## Multi-lease retry ordering

The lease release closure retains failed obligations in acquisition order. Every pass walks that retained set backwards, so retries preserve strict LIFO ordering even when several releases fail. The new regression test acquires two leases, makes the first release attempt for both fail without relinquishing the lease, and verifies the second pass retries newest-to-oldest.

## Context teardown reentrancy

`EvaluationContext.Close` previously had no explicit active-close guard. A Host lease cleanup callback could recursively invoke `Close` while the outer call was iterating the same pending-cleanup slice. The new `closeActive` guard rejects nested calls with `ErrEvaluationContextCloseReentrant`; a deferred reset preserves the ability to call Close again after the outer attempt returns.

## Regression tests

- `TestAcquireHostArgumentLeasesRetriesFailedReleasesInLIFOOrder`
- `TestEvaluationContextCloseRejectsReentrantCloseFromHostLeaseCleanup`

## Commits

- Close guard state and sentinel: `852b5536f60fa1f5fb1c37186279dccdbfbb708e`
- Close reentrancy implementation: `42c50fa046c6e0379652b7e39c013aeba0c94618`
- Multi-lease LIFO regression: `49072323dd6ed77f5bd1a0e48847cefce0d6a55c`
- Close reentrancy regression: `f63a15693c5c4aa0633e49ab3cdd9775117c1f35`

## Validation

No local Go tests, race detector, vet, or formatting checks are claimed. The repository is not checked out in the execution container. CI results must be evaluated by runner assignment and actual executed steps.

The public package also re-exports `ErrEvaluationContextCloseReentrant` so Session/API callers can inspect the nested-close rejection without importing the internal interpreter package.

Actions run `47687066751` for main head `512c71eb` completed with both Linux and Windows jobs unassigned (`runner_id=0`, empty steps). No test process ran; no passing test result is claimed.
