# 2026-12-07 — Automation ByRef cell LIFO with reentrant cleanup

## Coverage extension

Extended automation_owned_reference_cell_lifo_retry_test.go with TestAutomationOwnedReferenceCellRetryCleanupKeepsReentrantOwnerNewest.

The test starts with three failed cleanup obligations (A, B, C). During retry, B's Release callback re-enters the cell and registers a newer owned obligation D, while A and B remain failed. The next retry must therefore release D, B, A, proving that failed older obligations retain acquisition order and callback-registered newer work is appended behind them in that queue. This also exercises that callbacks execute without cell.mu held.

## Expected observable sequence

- First retry: C, B, A. C succeeds; B registers D and fails; A fails.
- Second retry: D, B, A. All remaining obligations succeed.
- The pending queue is empty afterward.

## Verification

Test commit: c4063f27. GitHub Actions run 47774351000 reports both Go 1.23 and Windows native Automation jobs failed with steps=null and logs_url=null. No runner steps are exposed; no Go test, formatting, race, vet, or Windows native result is claimed.
