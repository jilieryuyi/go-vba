# ByRef recovery lease: partial acquisition is cleanup-only

Date: 2026-12-09

## Defect found after the partial-acquire fix

Retaining a non-nil release callback returned together with an acquisition error prevents losing cleanup ownership, but treating that callback as an ordinary successful lease is unsafe. A later retry could otherwise perform the compensating Host write while the adapter had explicitly reported that acquisition failed.

## Implementation

- Added an internal `recoveryLeaseAcquired` state bit to distinguish a usable lease from a cleanup-only callback.
- When an acquisition returns both a callback and an error, the task retains the callback but marks the lease unusable.
- A retry must release that partial lease first. If release fails or panics, the callback remains retained and no Host write or new acquisition occurs.
- Once cleanup succeeds, retry performs a fresh acquisition. Only a successful acquisition permits the Host restore.
- Successfully acquired leases remain reusable across a failed Host write; successfully restored tasks continue to retry only release.
- Clarified the public adapter contract: callbacks returned with acquisition errors are cleanup ownership, not permission to perform Host writes.

## Regression coverage

Extended `class_byref_recovery_partial_acquire_test.go` to make the first cleanup attempt fail. It verifies that:
1. the initial partial acquisition does not trigger a Host write;
2. a failed cleanup retains the callback and does not reacquire or write;
3. successful cleanup is followed by a fresh acquisition;
4. the Host write occurs only after that fresh acquisition succeeds;
5. final acquire/write/release counts are 2/1/3, with the original Host value restored.

CI must execute the Go test suite before this change can be considered runtime-verified.
