# 2026-12-08 — Unwinding mutually-owned class instances during disposal

## Problem

Reference-counted class instances can own one another through object fields. Explicitly disposing one member of such a cycle enters the second object's disposal; releasing the second object's back-reference then attempts to recursively enter disposal on the first object, which is already tearing down. Returning the generic disposal-in-progress error leaves both environments with retry obligations that cannot make progress through the same cycle.

## Change

Updated `classInstanceReferenceLease.Close` so that, after committing a reference decrement, it does not recursively call `dispose` when that instance is already in a disposal operation. The active outer disposal owns cleanup and will finish closing the object's fields. This preserves the lease's committed decrement and avoids same-object recursive teardown.

Added `TestMutuallyOwnedClassInstancesCanDisposeWithoutRecursiveReentry`:
- creates two class instances;
- stores an owned reference from A to B and B to A;
- explicitly releases A;
- verifies both instances become disposed and both reference counts reach zero;
- verifies repeated release of B remains safe.

This is deterministic teardown of an explicitly released object graph, not a general tracing garbage collector. Unreachable cycles that are never explicitly/contextually disposed still require a future cycle-collection policy.

## Commits

- `05f3b7261ed195d0e78247c1db81a72ea39e665c` — lifecycle fix
- `7c509caab86b90e877880a17805636a96b838185` — regression test

## Verification

No local Go tests or formatting were run. CI results must be checked; no passing result is claimed.
