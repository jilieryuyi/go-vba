# ByRef panic unwind and repeated activation cleanup retry

Date: 2026-12-06

## Changes

### Committed ByRef writes survive Host panic

Added `TestNestedArrayElementByRefMutationSurvivesHostPanicUnwind`.

A caller array element is passed ByRef through an outer procedure into an inner
procedure. The inner procedure mutates the element and then invokes a Host
callback that panics. The test asserts:

- The original Host panic propagates unchanged.
- Procedure/call execution depths and the call stack are restored.
- The caller's array element retains the completed ByRef write.
- Context teardown remains possible after unwind.

This pins the intended boundary: a panic does not roll back an already
completed ByRef assignment, and unwinding a callee must not release caller
storage.

### Repeated failure while retrying an activation

Strengthened `TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose`
to inject two consecutive Release failures. The first Context.Close must keep
the failed activation attached; a second Context.Close must complete it. The
caller-owned reference can be released independently while the retained frame
still owns its ByVal snapshot.

## Commits

- `75cd5f98`: panic after nested array ByRef mutation.
- `ceb0daf4`: repeated activation cleanup failure retry.

## Verification

Not execution-verified. No claim is made that gofmt, focused tests, full tests,
race tests, vet, or Windows Automation passed. Previous Actions failures were
caused by runner allocation failures before any job steps executed.

Run when runners are available:

```sh
gofmt -w internal/interpreter/array_element_duplicate_byref_alias_test.go internal/interpreter/procedure_frame_panic_cleanup_retry_test.go
go test ./internal/interpreter -run 'NestedArrayElementByRefMutationSurvivesHostPanicUnwind|ProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose' -count=1
go test ./...
go test -race -count=1 ./...
go vet ./...
```

## Next

Cover the same panic boundary for a nested UDT field and a Host indexed
property l-value. Inspect whether a Release failure during the unwind can
coexist with a caller-visible ByRef write without losing either owner.

### Nested UDT field panic coverage

Added `TestNestedUDTFieldByRefMutationSurvivesHostPanicUnwind`. It passes a
UDT field through two ByRef procedure frames, mutates it, then triggers a Host
panic. The test checks that the caller's UDT field retains the write and that
procedure/call state is restored.

Commit: `672675be`.

The remaining next step is the Host indexed-property l-value variant, with a
Release failure during unwind where the fixture can exercise that ownership
path without relying on ungrounded assumptions.
