# 2026-12-06 — With over UDT array elements

## Change

A With receiver can now be an indexed UDT array element such as `With target.Items(0)`. The existing lvalue resolver already produces a stable array-element proxy for the indexed expression; With stores that proxy in `withCellStack` alongside the receiver value.

The missing case was a nested implicit member path inside that With block. For an assignment such as `.Leaf.Value = ...`, resolving the parent of `.Value` must understand that `.Leaf` starts at the active With storage cell. `resolveUDTFieldParent` now resolves a receiver-less member against the top With cell, validates that the live value is a UDT, and returns its nested field cell. The ordinary UDT field-cell machinery then performs write-through to the original array element.

## Regression

Added `TestWithUDTArrayElementRetainsNestedFieldStorage`:

- Declares a container UDT with a dynamic array of item UDTs.
- ReDims the array and initializes a nested leaf field.
- Enters With using an indexed array element.
- Updates and rereads the nested field through implicit members.
- Verifies both the observed value and the value stored in the original array element.
- Checks that both With stacks are empty after execution.

## Validation

Changes and regression coverage are committed to main. CI runner allocation remains unavailable in recent runs; no test pass is claimed.
