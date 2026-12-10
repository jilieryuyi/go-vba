# Collection and Dictionary backing-storage retention fix — 2026-12-10

## Problem

Both `Collection.Remove` and `Dictionary.Remove` shortened a slice with `append(slice[:i], slice[i+1:]...)` but left the old final element in the backing array. The logical slice no longer exposed that slot, yet the backing array still held the removed `Variant` (or Collection key/value pair). If the removed value referenced a large object graph, that graph could remain reachable while the container retained its capacity.

## Change

- `Collection.Remove` now clears the vacated `collectionItem` slot after compaction.
- `Dictionary.Remove` now clears the vacated key `Variant` slot after compaction.
- Added regression tests that inspect the backing-array slot after removal.

The changes do not alter lookup order, one-based Collection indexing, Dictionary insertion order, or public API behavior.

## Validation

Changes are committed. Go formatting, unit tests, race tests, and full-suite validation have not been executed in this environment; CI must provide the execution result.
