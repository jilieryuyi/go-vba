# Development addendum — multiple child Environment blocker diagnostics

Date: 2026-12-09

## Change

Added a regression test for two sibling module Environments that both fail cleanup while sharing one project/root Environment. The test requires the first `Close` error to identify both child labels, verifies the shared parent is not released, and confirms a later `Close` retries both children before releasing the parent.

This covers the diagnostic aggregation boundary rather than only the single-child case: one failed child must not hide another independent child that also prevents ancestor teardown.

## Validation

The test was committed to `main`. It has not been executed locally in this session. CI must be checked before treating the regression as passing.
