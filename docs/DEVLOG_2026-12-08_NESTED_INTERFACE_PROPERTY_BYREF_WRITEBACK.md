# Nested ByRef forwarding for interface-valued Property Get write-back

## Context

The existing integration regression verified that passing an interface-valued `Property Get` directly to a `ByRef` parameter preserves the property's assignable location. Replacing the parameter must flow back through the matching `Property Set`, rather than changing only a detached temporary.

## Change

Extended `TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter` with a second procedure frame. The caller now passes `holder.Child` to `ForwardReplaceInterfaceChild`; that procedure forwards its `ByRef` parameter to `ReplaceInterfaceChild`, which replaces it with a different implementation of the same interface.

The final assertion still reads `holder.Child` and checks that the stored object is `SecondByRefPropertyChild`. This exercises preservation of the property write-back reference across nested ByRef forwarding.

## Validation

No local Go toolchain execution is confirmed. The change is committed but not yet validated by focused tests, the full suite, race, vet, or Windows native Automation.

## Follow-up

Extend this coverage to accessor error/unwind paths only after checking existing property-reference ownership and cleanup tests; do not assume a failed accessor should roll back ByRef mutations that already completed.
## Error-unwind extension

Extended the integration regression to exercise a completed interface replacement followed by a later nested procedure error. `ForwardReplaceInterfaceChild` forwards the Property Get-backed ByRef reference to `ReplaceThenFailInterfaceChild`; that procedure performs the replacement and then raises an unresolved-call error. The caller handles the error with `On Error Resume Next`, captures `Err.Number`, and continues. The test then checks that `holder.Child` still resolves to `SecondByRefPropertyChild`, the error was observable, execution continued, and procedure frames were restored.

This is intentionally an error-after-mutation scenario, not a binding failure. Existing ByRef error-semantics tests establish that completed writes are not rolled back merely because a later statement fails. This regression checks that the property write-back location survives the additional forwarding/unwind layers.
## Indexed Property ByRef lease across an intermediate frame

Extended `TestIndexedPropertyByRefSnapshotReleasedWhenCallerFrameUnwinds` in `internal/interpreter/indexed_property_byref_frame_cleanup_test.go`. The indexed property expression is now passed to an intermediate `ForwardTarget` procedure as ByRef, then forwarded to the deepest `MutateThenPanic` procedure. The deepest procedure mutates the property and panics.

The existing ownership assertions remain in place: all retained snapshots except the deliberately failing lease must be released during unwind; the failed Release is retried by `Context.Close`; the source object slot remains owned until context teardown; and the original panic payload and interpreter frame restoration are preserved. This exercises the cleanup obligation across one additional ByRef activation without changing the expected ownership contract.

Validation remains unconfirmed: no local Go toolchain execution is available in this editing pass.
## Returned-error unwind for forwarded indexed Property ByRef leases

Added `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` alongside the existing panic-unwind regression. It reuses the object-valued indexed Property Get l-value and the intermediate `ForwardTarget` ByRef activation, but the deepest callee now returns a normal error after mutating the target.

The test checks that the original error remains discoverable with `errors.Is`, the caller environment and call frames are restored, the deliberately failed snapshot Release remains pending after unwind, `Context.Close` reports and retries it, and final object-reference accounting balances. This complements the panic path without conflating callback panic conversion with ordinary error propagation.

Validation is not yet confirmed: no local Go execution is available in this pass.
## Caller Resume Next after forwarded indexed Property ByRef error

Refined `TestIndexedPropertyByRefSnapshotReleasedWhenForwardedCallReturnsError` so the caller's `Run` procedure uses `On Error Resume Next` around the nested `ForwardTarget` call, captures `Err.Number`, and executes a subsequent statement. The test now checks that the handled error is observable and caller execution continues, in addition to the existing frame-restoration and retryable object-reference cleanup assertions.

This specifically exercises normal error propagation into the caller's VBA error handler rather than only checking an unhandled Go error returned by `Context.Execute`. The test is still source-level coverage until a Go runner executes it; no pass is claimed.
