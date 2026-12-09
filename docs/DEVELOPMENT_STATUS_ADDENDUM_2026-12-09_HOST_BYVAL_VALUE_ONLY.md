# Development status addendum — Host ByVal value-only staging

Date: 2026-12-09

## Implemented contract

Host entry-point arguments now have a strict separation between values and writable storage references:

- A Host `ArgumentReference` is valid only for a VBA `ByRef` parameter.
- A Host `ByVal` parameter receives a cloned `HostCallArgument.Value`; the runtime does not read or write a supplied Host reference.
- Each `ParamArray` element is likewise a value input and cannot carry a Host reference.
- The invocation preflight rejects reference-bearing ByVal/ParamArray inputs before Host identity callbacks, transaction identity negotiation, lease acquisition, and the first Host read.
- Missing Optional arguments cannot simultaneously carry a Host reference.

This prevents a Host adapter from accidentally turning a VBA value parameter into an implicit storage read, and ensures the call frame owns its own value snapshot.

## Existing regression coverage

- ByVal array mutation does not modify caller array storage.
- Rebinding a ByVal Object parameter does not replace the caller's slot; the copied value retains the same object identity.
- Object references used by ByVal parameters receive activation-scoped ownership and are released with the frame.
- Nested object references inside a ByVal Variant array are included in activation cleanup.

## Commits

- `3aa18ce8`: pass ByVal Host arguments as values.
- `cccfe647`: make Host ByVal staging value-only.
- `bc1e76d`: align regression fixtures with the value-only Host contract.
- `bfbe3846`: record the handoff.

## Verification boundary

The latest workflow run associated with `bfbe3846` is `48198721446` and concluded with failure; the combined status endpoint returned no status entries. The available metadata does not identify a failing test or provide usable execution evidence. Do not mark this change as CI-verified.

## Next work

1. Add negative tests for ByVal and ParamArray references, asserting rejection occurs before every adapter callback.
2. Include typed-nil reference inputs and ensure no identity/transaction/lease/read method is invoked.
3. Assert the original caller values and returned argument snapshots remain unchanged on preflight rejection.
4. Run focused and full Go tests, race detection, vet, and Windows native Automation tests when a functioning runner is available.


## Additional preflight regressions (2026-12-09)

- Added `internal/interpreter/host_procedure_byval_preflight_test.go`.
- `TestHostProcedureRejectsByValReferenceBeforeAdapterCallbacks` supplies a callback-instrumented Host reference to a ByVal parameter and asserts rejection occurs without identity, lease, or Read callbacks. It also checks the returned value snapshot remains unchanged.
- `TestHostProcedureRejectsTypedNilByRefBeforeAdapterCallbacks` verifies a typed-nil reference is rejected as `ErrUnsupportedArgument` before capability negotiation.
- Commit: `78872227`.
- These tests have been committed but have not yet been executed in a Go test runner. They are not reported as passing.
