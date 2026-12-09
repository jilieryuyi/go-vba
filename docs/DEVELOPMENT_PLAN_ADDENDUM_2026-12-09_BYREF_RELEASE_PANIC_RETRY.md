# ByRef recovery lease release panic and retry contract

Date: 2026-12-09

## Contract

A recovery-lease release callback that returns an error or panics remains an outstanding cleanup obligation. GoVBA retains the callback and retries it on the next recovery attempt. If the restore completed before release failed, the task records that fact and does not repeat the Host write; a later attempt performs cleanup only.

Because a panic may occur after the adapter has partially or fully released its underlying resource, a release callback exposed to GoVBA must be retry-safe and idempotent. It should treat an already-released lease as successful cleanup, or otherwise provide an equivalent stable completion check. GoVBA cannot infer the callback's side-effect boundary from a panic.

## Regression

Added `TestByRefRecoveryReleasePanicRetainsCompletedRestoreAndRetriesRelease`. The test verifies that:
- the release panic is contained and reported as a release failure;
- the successful restore remains marked complete;
- the exact release callback remains retained;
- retry invokes release again without reacquiring the lease or repeating the Host write;
- the task is removed only after the release callback succeeds.

This test verifies GoVBA's retention behavior. Each Host adapter remains responsible for testing idempotent release after errors and panics at every internal cleanup boundary.
