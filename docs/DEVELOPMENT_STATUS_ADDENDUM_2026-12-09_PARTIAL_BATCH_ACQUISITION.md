# Development status — partial batch lease acquisition cleanup

Date: 2026-12-09

## Verified contract

A batch provider may return both a non-nil lease and an error from `BeginDispatchReferenceWriteBatch`. This represents a partially acquired resource and must not be treated as a clean acquisition failure.

The cross-domain coordinator already:
- records the non-nil lease as acquired before inspecting the returned error;
- stops acquisition and performs no revision checks or writes;
- closes every acquired lease in reverse lock order;
- joins the acquisition error with any cleanup errors.

## New regression assertion

Extended `TestAutomationDispatchReferenceSetReleasesPartiallyAcquiredDomainsInReverseOrder` so the second provider returns a lease plus an acquisition error, and that lease's `Close` also fails.

The test now verifies:
- both the acquisition and Close errors remain observable;
- the partially acquired lease is closed;
- the earlier successfully acquired lease is also closed;
- release order remains reverse acquisition order;
- no caller destination is written.

## Commit

- Test: `8ce198b37194471597c9fd9745407faee7f1ce85`
- Plan: `85ea72d74145aeb12bfc145d9ffc0ecd51d29d3c`

## Validation boundary

No successful test execution is claimed. GitHub Actions runner allocation failures have prevented the workflow from reaching its test steps. Focused and full test execution remains outstanding.

## Design note

The runtime can close a lease returned with an error, but it cannot safely recover a resource that an adapter acquires and then loses before returning or exposing the lease. Adapter implementations must therefore ensure their acquisition callback either returns an explicit cleanup handle for every partial acquisition or internally cleans up resources before returning an error/panicking.

A Close error or panic also leaves the actual release state adapter-defined and potentially uncertain. The runtime must not blindly call Close a second time unless the adapter contract explicitly guarantees idempotent Close. Compensation after uncertain release remains deferred until all Close callbacks have been attempted.
