# Intermediate getter failure in nested With receivers

Added `TestWithNestedIndexedReceiverStopsAfterIntermediateGetterFailure`.

The receiver expression is a nested chain:

```vb
With root.Child.Item(NextAfterNestedWithGetter())
    .Value = 99
End With
```

The root object's `Child` Property Get deliberately fails. Independent counters verify that:
- the intermediate getter runs exactly once;
- the later index expression is never evaluated;
- the indexed `Item` getter is never invoked;
- the original intermediate getter error remains discoverable;
- With, call, and execution state is fully unwound.

This complements the successful nested-chain test and the terminal indexed-getter failure test. It establishes a short-circuit boundary: once an intermediate receiver segment fails, no later segment may produce side effects.

## Validation

The regression test is committed, but it has not been executed locally in this pass. The latest Actions runs have failed while exposing no job steps or logs, so the result remains unverified.

## Next

Extend the nested receiver tests to exercise object reference ownership across normal exit, intermediate failure, and Resume Next handling. Then investigate CI diagnostics independently rather than assuming these failures originate in the new tests.
