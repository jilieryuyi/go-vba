# Primary VBA error precedence in joined Host cleanup failures

## Problem

`HostArgumentTransactionError` exposes its primary execution/commit error before Rollback and Close errors through ordered multi-error unwrapping. A primary VBA `RuntimeError` can therefore be followed by a cleanup `HostError`.

The previous `MapError` implementation called `errors.As(err, &host)` across the entire tree before checking for a `RuntimeError`. Since `errors.As` traverses joined branches, a later cleanup HostError could incorrectly supply the VBA-facing metadata.

## Change

`MapError` now walks ordered unwrap branches to find the first explicitly typed `RuntimeError` or `HostError`, maps that branch first, and retains the full outer wrapper tree as the resulting cause. This preserves primary VBA metadata while keeping cleanup diagnostics available through `errors.Is` and `errors.As`.

## Regression

`TestMapErrorPrefersPrimaryRuntimeErrorOverJoinedCleanupHostError` covers:
- Primary RuntimeError metadata and call stack.
- Later cleanup HostError metadata and its provider cause.
- An additional outer adapter wrapper.
- Preservation of both branches through the mapped error chain.

## Commits

- `2e86904a14bc894ae93d480b4f1db8c6ae903fb5` — runtime mapping fix.
- `8ee9de406586ad5ba7c88c81549a170288cc76ef` — regression test.

## Validation

No local or CI test execution has been confirmed for these commits. Do not treat the regression as passing until the focused runtime tests and full suite execute successfully.

## Interpreter-boundary regression

Added `TestMapExecutionErrorKeepsTransactionPrimaryVBAErrorAheadOfCleanupHostError`, constructing the same structured `HostArgumentTransactionError` returned by the Host transaction boundary. It asserts that the primary RuntimeError (728) supplies VBA metadata while the cleanup HostError and both provider causes remain discoverable.

Additional commits: `fdf4d667db9c5f391bebdf8233100ce3403fad51`, `1f7b71865238063b36d10817fd97a0cc2af0b978`.

Validation: local clone/test execution was attempted but the environment could not resolve github.com. No local or CI pass is claimed.
