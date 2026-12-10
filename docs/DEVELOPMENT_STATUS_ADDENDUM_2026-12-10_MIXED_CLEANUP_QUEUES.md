# Development status addendum — 2026-12-10 mixed cleanup queues

## Implementation

- Updated `publicHostArgumentTransactionAdapter.Close` to retry pending clone-rollback cleanup and staged-snapshot cleanup during the same Close pass.
- The previous sequential early-return behavior could starve the stage queue whenever clone rollback failed (or vice versa, if the order changed). Close now invokes both retry helpers and joins their errors.
- Each retry helper continues to restore only failed entries. Successful entries are not requeued.
- The existing post-retry queue check remains the Host Close barrier, including cleanup obligations registered reentrantly while either batch is running.

## Regression

Added `TestPublicHostTransactionCloseRetriesBothCleanupQueuesInOnePass` in `host_argument_transaction_mixed_cleanup_test.go`.

The test prepares:
- a pending recursive clone rollback whose immediate rollback and first Close retry fail;
- an independent staged snapshot whose first Close retry fails.

It asserts that one Close pass attempts both queues, both failed obligations remain queued, Host Close is withheld, a later pass drains both queues, and Host Close is invoked exactly once. It also checks the caller-owned source array's independent lease accounting and Close idempotence.

## Commits

- `328998a` — retry both cleanup queues in each Close pass.
- `0f80724` — add mixed-queue regression.
- `4e2dbeb` — correct deterministic failure budgets in the fixture.
- `9d2fc9a` — correct final source lease accounting assertion.

## Validation status

The GitHub connector currently reports no commit status entries for the latest commit. No local Go toolchain execution is available through this workflow, and no passing test, race, vet, or Windows Automation result is claimed. The regression is committed but remains unverified until it is executed by CI or locally.

## Next

- Inspect the next cleanup edge: when one queue succeeds while the other queue's callback registers new work into the already-drained queue.
- Add a mixed success/failure/reentrant-registration regression to prove the final queue barrier catches both same-queue and cross-queue additions.
- Restore actionable CI logs and run focused tests before broad validation.

## Cross-queue reentrant registration follow-up

Added `TestPublicHostTransactionCloseBarrierCatchesCrossQueueRegistration` to `host_argument_transaction_mixed_cleanup_test.go`.

The staged-snapshot Release callback registers a pending clone rollback after the Clone queue has already been processed in that Close pass. The test asserts that the final queue barrier detects the new Clone obligation, withholds Host Close, and allows a subsequent Close to drain it before closing the Host transaction.

Validation update:
- GitHub Actions run `48500568104` was created for this change.
- Both Go 1.23 and Windows native Automation jobs reported failure, but GitHub returned `steps: null` and `logs_url: null`; downloading either job log returned `BlobNotFound`.
- The failure therefore cannot be attributed to a source/test assertion from available evidence. No passing CI or local Go test result is claimed.
