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