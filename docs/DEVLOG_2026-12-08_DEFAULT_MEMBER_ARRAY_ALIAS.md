# Development log — aliased array-element references in Default Member calls

Date: 2026-12-08

## Change

Added `TestHostDefaultMemberInvocationForwardsAliasedArrayElementReferences`.

The test supplies the same VBA array element twice to a Host Default Member call:

```vb
result = obj(items(0), items(0))
```

It verifies that both Host arguments carry references with the same non-empty storage identity, and that writes through both aliases are visible in the original array element. The current test Host increments each reference in sequence, so the shared element advances from 12 to 14.

This extends the previous array-element forwarding regression from a single reference to alias preservation across multiple argument slots.

## Validation

The test and documentation commits are on main. CI execution is not yet confirmed. Do not mark this regression passing until a runner actually executes the Go test suite.

## Commit

- `2fde64f72632c746ef154605540ef65b2c4aa394` — alias regression.
