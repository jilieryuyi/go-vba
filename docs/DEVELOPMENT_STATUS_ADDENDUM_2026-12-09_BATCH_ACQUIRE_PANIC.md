# Development status — cross-domain batch acquisition panic

Date: 2026-12-09

## Changes

- Added `TestAutomationDispatchReferenceBatchAcquirePanicReleasesEarlierLeases`.
- The test makes the first domain acquire successfully and the second domain panic during acquisition.
- It verifies that the panic is surfaced as `DispatchReferenceCallbackPanicError` with operation `DispatchReference.BeginBatchWrite`.
- It verifies the earlier lease is closed exactly once, in reverse unwind order, and no caller writes occur.
- Clarified the public adapter contract: resources acquired internally before an acquisition panic must be cleaned up by the adapter because no lease can be returned; a non-nil lease returned alongside an error is instead closed by the runtime.
- Clarified that runtime calls batch lease Close at most once. After Close error/panic, release state is unknown and must not be retried unless a future explicit adapter capability defines safe idempotence.

## Commits

- Test: `697b81a436d2e68de81e71fd330b4e5edef7b5f1`
- Contract comments: `096312f54711956cdeacf036cb5c3df64534662d`
- Plan: `d210dab4f71826c310f989630603015836b3c61d`

## Validation boundary

No test success is claimed. The latest known GitHub Actions runs have failed before runner allocation and before any steps execute. The focused test, full Linux/Windows suites, race tests, vet, and native Windows Automation tests remain to be run on functioning runners.
