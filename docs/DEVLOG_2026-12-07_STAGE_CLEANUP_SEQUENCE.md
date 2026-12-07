# 2026-12-07 — reserve cleanup order for direct Stage releases

## Follow-up audit finding

The previous concurrent-retry fix reserved sequence numbers before callbacks in `closeOwners`, but two direct Stage paths still called `AutomationOwnedValue.Close` first and only enqueued the failed owner after the callback returned:

- Replacing an existing staged owner in `Stage`.
- Releasing a rejected candidate in `closeRejectedStage`.

A Release callback could block or re-enter and enqueue a newer cleanup obligation before the older direct-release path reserved its sequence. The older owner could then be assigned a later sequence, recreating the ordering defect through a different entry point.

## Production fix

Added `closeOneOwned`:

1. Reserve the owner's stable cleanup sequence under `tx.mu`.
2. Release `tx.mu`.
3. Invoke `owner.Close()` with no transaction lock held.
4. Reacquire `tx.mu`.
5. Merge the owner into pending on failure, or discard its sequence metadata on success.

Both Stage replacement and rejected Stage now use this helper. External Release callbacks remain outside transaction locks.

## Regression test

Added `TestAutomationOwnedReferenceRejectedStageReservesOrderBeforeRelease`.

The test blocks older owner A inside its rejected-Stage Release callback. While A is blocked, newer owner B fails Release and becomes pending. A then fails. The subsequent RetryCleanup must release B before A.

Expected callback sequence: `A, B, B, A`.

## Commits

- Production helper and Stage integration: `14d2ceb9ac8cf0d4f2f30b1040468b28f8da7248`
- Regression test: `92554a829f94f5d2df119321748e9da46e7e0f83`
- Import ordering: `e3ec2e8087115d89aa19763663abdaa12368fc88`

## Verification

No Go toolchain execution is available in this work session. The new test and existing suite have not been compiled or run here. Do not report tests, race detector, vet, or native COM as passing without runner evidence.

## Next

Continue the transfer audit, especially StageBatch replacement and the exact point at which newly created staged owners become cleanup obligations. Add a multi-owner reentrant batch test that verifies original owners retain their sequence ahead of callback-created pending entries.
