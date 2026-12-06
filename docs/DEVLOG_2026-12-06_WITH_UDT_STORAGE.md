# 2026-12-06 — Writable UDT With receivers

## Problem

A With receiver was previously retained only as a Variant snapshot. That was sufficient for reading fields, but a leading-dot assignment such as `.Count = .Count + 1` had no stable path back to the original UDT variable.

## Implementation

- Added a parallel `withCellStack` containing the stable interpreter variable cells for addressable UDT With receivers.
- `executeWith` resolves the receiver lvalue when the evaluated receiver is a UDT and stores that cell alongside the receiver Variant.
- Leading-dot UDT assignments now call the existing `udtFieldCell` implementation, preserving declared field constraints, nested write-back, fixed-string behavior, and array-field lifecycle handling.
- Leading-dot UDT reads use the live cell value when available, so writes earlier in the same With block are immediately observable.
- Added the cell stack to `resumeExecutionState` and `resumeContinuationError`. Resume / Resume Next replay restores both the receiver values and their storage cells; repeated faults reattach both snapshots.

## Regression coverage

- Assign multiple fields through `With record` and read a field again after writing it.
- Resume Next from an error inside a UDT With block, then write the remaining field through the original storage cell.
- Assert both With stacks are empty after normal completion and error recovery.

## Boundary

A UDT returned as a temporary expression can still be read through With, but cannot be written through because it has no stable assignable storage cell. The interpreter reports that boundary instead of mutating a detached copy.

## Validation

The source and regression tests are committed to main. GitHub Actions runs still terminate before runner allocation (runner_id=0 and no steps), so the tests have not yet been executed by CI.
