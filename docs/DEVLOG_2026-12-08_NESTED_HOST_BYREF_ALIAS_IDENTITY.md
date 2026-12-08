# Nested Host receiver ByRef alias identity

## Change

Added `TestNestedHostReceiverExternalIndexedPropertyByRefAliasesShareStorage` to the interpreter Host member regression suite.

The test invokes an external `Mutate` method with two separately constructed references to the same indexed external property. Both references are reached through the nested Host receiver `root.Child`, and the named index arguments are supplied in different source orders.

## Invariants

- The nested `Child` getter executes once for each of the three explicit receiver occurrences.
- ByRef capture and write-back do not trigger additional receiver getter calls.
- The two independently constructed indexed-property references expose the same storage identity after named-argument normalization.
- Writes through the first ByRef alias are visible through the second alias, and the final value is committed to the shared property.

## Validation

The regression and plan update are committed. The test has not yet been executed here; recent GitHub Actions runs have failed before runner allocation. A functioning Go 1.23 runner is still required for focused and full-suite validation.