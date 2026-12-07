# Compensate the failing Automation ByRef target

Date: 2026-12-07

## Defect

`AutomationDispatchReferenceSet.WriteBack` previously added a binding to the compensation list only after `DispatchReference.Write` returned nil. A host adapter is allowed to partially mutate caller storage and then return an error. In that case, the binding that returned the error was omitted from compensation, leaving its caller-owned value changed even though WriteBack reported failure.

## Fix

The current binding is now added to the compensation list immediately before invoking its host Write method. If the write fails, compensation therefore restores the failing target first, then earlier targets, in reverse invocation order. Any failed restoration remains in the existing `compensationPending` queue and can be retried through `RetryCompensation`, subject to the optional `DispatchReferenceLifecycle` validation.

## Regression coverage

- `TestAutomationDispatchReferenceSetCompensatesPartiallyFailedCurrentWrite` injects a host Write that changes storage and then returns an error. It asserts both the failing target and earlier successful target are restored.
- Updated `TestAutomationDispatchReferenceSetReportsCompensationFailure` to verify compensation of the failing target succeeds while an earlier target's compensation remains pending and retryable.

## Verification

No local Go command was executed. Run:

```sh
gofmt -w internal/runtime/automation_dispatch_reference.go internal/runtime/automation_dispatch_reference_test.go
go test ./internal/runtime -run 'TestAutomationDispatchReferenceSet(CompensatesPartiallyFailedCurrentWrite|ReportsCompensationFailure|CompensatesEarlierWrites|RetriesMultipleCompensationsInReverseOrder|DoesNotRetryExpiredReference)$' -count=1
go test -race ./internal/runtime
go test ./...
go test -race ./...
go vet ./...
```
