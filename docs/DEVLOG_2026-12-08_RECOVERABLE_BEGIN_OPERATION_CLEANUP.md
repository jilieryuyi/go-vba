# 2026-12-08 — recoverable BeginOperation cleanup ownership

## Changes

Added two interpreter-level regressions in
`internal/interpreter/host_procedure_transaction_test.go`.

### Partial handle returned with error

`TestRecoverableBeginOperationRetainsPartialHandleWhenClosePanics` models a
recoverable operation coordinator that reserves/allocates a transaction,
returns the handle together with an initialization error, and then encounters a
panic on its first Close. The invocation must not Rollback the partial handle.
The failed Close obligation is retained by EvaluationContext and retried during
context teardown. The test checks both error causes, unchanged Host data,
BeginOperation/Begin = 1/1, Rollback = 0, and Close = 2 after teardown.

### BeginOperation panics before returning a handle

`TestRecoverableBeginOperationPanicLeavesUnreturnedResourcesAdapterOwned`
models an adapter that allocates internal resources and panics before a
transaction handle can be transferred. GoVBA reports the panic but cannot
release a handle it never received. The adapter's own Begin implementation
records and owns the partial-resource cleanup. The test checks that no
Rollback/Close or EvaluationContext cleanup callback is fabricated, and Host
data remains unchanged.

## Commits

- `281c14084706ac270569d6a3b162fa84d432c07b` — partial handle + Close panic.
- `466045049bef035a6207f585a43e7e71005c30fb` — BeginOperation panic ownership.

## Validation

Workflow lookup returned no push run for the latest commit. No gofmt, focused
test, full suite, race, vet, or Windows Automation pass is claimed.

## Contract conclusion

The recoverable operation path must obey the same ownership boundary as
ordinary Begin: a returned partial handle is caller-owned and must be closed;
resources allocated before a panic that prevents handle return remain
adapter-owned and must be cleaned up by the adapter.

## Next

Add operation-reservation semantics tests: same OperationID + same fingerprint
must not create a second execution owner; same OperationID + different
fingerprint must be rejected; an uncertain reservation response must not
trigger an unsafe duplicate invocation.
