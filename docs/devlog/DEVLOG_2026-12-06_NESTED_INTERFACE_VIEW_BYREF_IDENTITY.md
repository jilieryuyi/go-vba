# Nested ByRef forwarding of distinct interface views

## Regression

Added `TestDifferentInterfaceViewsRetainIdentityThroughNestedByRefForwarding`.

Two independently stored variables expose the same concrete class through different interface contracts. An outer procedure forwards both typed references to an inner procedure. The inner procedure uses VBA `Is` and writes the right reference back through the left ByRef parameter only when the views identify the same object; otherwise it assigns `Nothing`. The caller then verifies that both references still identify the same concrete object.

This exercises interface projection, ByRef frame forwarding, object identity, and typed write-back together.

## Verification

- Test commit: `a5cb04d5`.
- No local Go test execution was performed; CI verification is pending.
- Previous run `47556687100` had no job steps or logs; its failed jobs were re-run, but no usable runner output was returned.
