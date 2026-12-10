# Development status addendum — 2026-12-10 Host Close reentrant clone rollback

## Change

- Added `TestPublicHostTransactionAdapterCloseDefersReentrantCloneRollbackUntilNextPass` in `host_argument_stage_array_ownership_test.go`.
- The regression starts with a pending recursive clone rollback whose first Release attempt failed.
- During the adapter's detached stage-cleanup pass, a Release callback registers that pending clone rollback with the adapter.
- The first `Close` must detect the newly registered clone-cleanup obligation and must not invoke the underlying Host transaction's `Close`.
- A second `Close` retries the exact rollback handle, then closes the Host transaction once. A third call remains idempotent.

## Commits

- Test: `defbbcaf03aa711be5519ec8c0d588d0a0d89f68`.
- Formatting-only follow-up: `f098334f5f759b217ea0259c03a3882cd368f989`.

## Validation

- GitHub Actions run `48488471598` was created for the formatting follow-up and completed with both Go 1.23 jobs marked failed.
- Both job records returned `steps: null`; no actionable compiler or test output was available.
- No passing test, race, vet, or Windows Automation result is claimed. Local execution remains unverified.

## Next

- Obtain a runner allocation with readable job steps/logs before treating the regression as validated.
- Continue the Host transaction adapter cleanup audit across both detached queues, including panic and retry ordering, without weakening the rule that Host `Close` must remain behind every outstanding cleanup obligation.
