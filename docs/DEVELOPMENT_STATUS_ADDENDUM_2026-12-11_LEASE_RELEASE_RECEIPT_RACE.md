# Development status addendum — 2026-12-11 lease release and receipt publication race

## Change

Added `TestRecoveryLeaseReleaseWaitsForInFlightReceiptPublication`.

The regression holds the receipt publication callback open while a concurrent lease release begins. It verifies that release cannot finish while publication owns the operation recovery gate. After publication returns, release completes; a subsequent publication attempt with the former token and epoch is rejected as stale, and its callback is not invoked.

The test checks the required ordering:

- an in-flight fenced receipt publication completes inside the recovery gate;
- lease release waits for that critical section;
- once release removes the ownership marker, the former owner cannot publish again.

The test synchronizes the release goroutine's start before asserting it remains blocked. A short bounded wait is used to observe non-completion while the first callback is deliberately held.

## Commits

- `7de951a805d70b6a06825dacef252e17da943470` — add release/publication race regression.
- `95b1d8350c5e12368f0d5f46141479c309baae05` — synchronize the release goroutine start in the regression.

## Validation

Committed to `main`. Previous Actions runs failed before allocating a runner (`runner_id=0`, zero steps). No compile, test, or race-detector success is claimed for this change.

## Next

Add corresponding coverage for verified stale-marker cleanup racing with receipt publication. Then audit durable marker removal and directory-sync failure behavior, including retry semantics after an unlink has happened but directory synchronization fails.
