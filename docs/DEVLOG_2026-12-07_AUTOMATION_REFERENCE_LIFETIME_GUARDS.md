# Automation dispatch reference lifetime guards

Date: 2026-12-07

## Change

The optional `DispatchReferenceLifecycle` capability is now checked at the points where the runtime first touches caller-owned storage:

- Before snapshotting a ByRef argument during `BindAutomationDispatchReferences`.
- Immediately before each forward `WriteBack` call.
- Before each initial compensation write.
- Existing `RetryCompensation` continues to validate before retrying.

If a reference expires after binding but before write-back, the runtime returns a contextual error and does not call its `Write` method. If a reference expires before compensation, that restoration is retained as pending rather than invoking an unsafe callback.

## Identity contract clarification

`DispatchReferenceIdentity` and `AutomationEventReferenceIdentity` now explicitly require a comparable identity that is stable for the operation and unique to one physical caller-storage location within that operation. Adapters that recycle native addresses or wrapper IDs must include a generation/token. The dispatch identity map is operation-scoped, not a process-wide registry.

## Regression coverage

- `TestBindAutomationDispatchReferencesRejectsExpiredReferenceBeforeSnapshot`
- `TestAutomationDispatchReferenceSetRejectsReferenceExpiredAfterBind`

## Verification

No local Go commands were executed. Run:

```sh
gofmt -w internal/runtime/automation_dispatch_reference.go internal/runtime/automation_dispatch_reference_test.go internal/runtime/dispatch.go
go test ./internal/runtime -run 'Test(BindAutomationDispatchReferencesRejectsExpiredReferenceBeforeSnapshot|AutomationDispatchReferenceSetRejectsReferenceExpiredAfterBind|AutomationDispatchReferenceSetDoesNotRetryExpiredReference)$' -count=1
go test -race ./internal/runtime
go test ./...
go test -race ./...
go vet ./...
```
