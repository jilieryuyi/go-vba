# Development Log: Per-leaf Automation Ownership Cleanup

Date: 2026-12-06

## Findings

The Automation owned-value abstraction previously delegated cleanup of an entire nested value tree to `CloseOwnedAutomationValue`. If one COM leaf released successfully and another failed, the owner retained the complete tree. Retrying the owner therefore called Close again on leaves that had already been released. In addition, `AutomationResourceScope.Close` re-appended its original resource snapshot after each pass, retaining completed records and duplicating failed records across retries.

## Changes

- `AutomationOwnedValue` now creates a dedicated `AutomationResourceScope` with one cleanup obligation per explicitly owned COM leaf.
- Nested SAFEARRAY leaves are registered in traversal order; reverse scope cleanup preserves reverse acquisition/release order.
- A failed leaf remains pending; successful leaves are discharged and never invoked again by owner retries.
- `Replace` transfers the old leaf cleanup obligations to the caller and installs a new scope for the replacement.
- `Take` disowns every leaf obligation before transferring the value.
- `AutomationResourceScope.Close` now retains only failed resources from its snapshot plus failed late registrations. Completed resources are pruned rather than accumulated or duplicated.
- Added regression tests for mixed-success array cleanup, Replace/Take ownership transfer, and cleanup-scope pruning.

## Tests added

- `TestAutomationOwnedValueRetriesOnlyFailedArrayLeaves`
- `TestAutomationOwnedValueReplaceTransfersOldCleanupObligations`
- `TestAutomationOwnedValueTakeDisownsEveryLeaf`
- `TestAutomationResourceScopeRetryRetainsOnlyFailedResources`

## Validation

No actual Go runner execution is confirmed. Run:

```sh
gofmt -w internal/runtime/automation_owned_value.go internal/runtime/automation_owned_value_cleanup_test.go internal/runtime/automation_resources.go internal/runtime/automation_resources_retry_pruning_test.go
go test ./internal/runtime -run 'AutomationOwnedValue|AutomationResourceScopeRetryRetainsOnlyFailedResources' -count=1
go test -race ./internal/runtime -run 'AutomationOwnedValue|AutomationResourceScopeRetryRetainsOnlyFailedResources' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Architecture

GoVBA remains an independent VBA language runtime. Office document-model functionality remains in the user's existing Go Office kernel and is intended to connect through a future Host Adapter.
