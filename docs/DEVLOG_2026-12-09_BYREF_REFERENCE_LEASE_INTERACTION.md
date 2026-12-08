# ByRef recovery and reference-lease retry interaction

Date: 2026-12-09

## Scope

P10-5 validates the interaction between retained Host ByRef compensation and the existing independently releasable Class reference lease. A lease close that reaches zero references attempts deterministic disposal; if recovery work is pending, disposal must be deferred without committing the lease as permanently closed.

## Regression

`TestClassInstanceReferenceLeaseRetriesAfterByRefRecovery` creates a Class instance, retains a reference lease, installs a pending compensation task, and verifies:

- First lease close returns `ErrClassInstanceByRefRecoveryPending`.
- The reference decrement is committed exactly once (`references == 0`) and `referenceDisposing` remains set, while the instance is not disposed.
- The recovery task can still be retried after the failed disposal attempt.
- Re-closing the same lease does not decrement twice and completes disposal after recovery succeeds.

## Design boundary

This change deliberately does not add a second ownership/lease object to each recovery task. The existing class reference lease already retains the disposal retry handle; the regression verifies that its committed-decrement/retry semantics compose correctly with the ByRef recovery shutdown gate. A task-specific lease would duplicate ownership and introduce additional cleanup ordering without a demonstrated need.

## Verification

The regression commit is pushed to main. Check its Actions run for allocated runner steps and test output before claiming the suite passes.
