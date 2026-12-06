# 2026-12-06 — Exit control transfers across nested loop and With scopes

## Changes

Added two source-level interpreter regressions:

- `TestExitDoInsideNestedWithForEachRestoresReceiversAndEnumerator`: exits an inner Do from nested With scopes inside For Each. It verifies both receiver scopes unwind, the enclosing enumerator continues, each item is processed once, and execution reaches the post-loop statement.
- `TestExitForInsideNestedWithAndForEachExitsNearestFor`: exits an inner counted For from nested With scopes inside For Each. It verifies Exit For targets the nearest For (not the outer For Each), both With receivers are restored, each enumerated item executes exactly two inner iterations, and the enumerator is not recreated.

Together these tests distinguish loop-target selection from lexical scope cleanup across nested control-flow constructs.

## Validation

Committed but not executed locally. CI must run the focused interpreter tests and the full supported Go test/vet matrix on an allocated runner. Recent Actions jobs have failed without runner steps or logs; this is not evidence of a test failure or success.

## Project boundary

These are VBA language-runtime semantics. Office object-model integration remains delegated to the Host Adapter over the user's existing Go Office kernel; no Office kernel functionality is duplicated here.
