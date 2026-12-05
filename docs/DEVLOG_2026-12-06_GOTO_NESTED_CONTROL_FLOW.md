# 2026-12-06 — Procedure-level GoTo regression coverage

## Scope

This increment adds focused regression tests for procedure-level label transfer across nested execution boundaries. It does not change the interpreter implementation.

## Added cases

- A `GoTo` issued from a nested `If` block transfers to a label in the containing procedure.
- Label names are compared case-insensitively, and duplicate labels are rejected before the first statement executes.
- A `GoTo` issued from an `If` nested in a `For` body exits the loop body and transfers to a procedure-level label. The test also checks the loop variable at the transfer point and verifies that `executeDepth` is restored.

## Validation

The changes were committed and GitHub Actions was observed to create a run for the new head commit. At the time of this note, the run was still queued; therefore none of the added tests is reported as passing. Earlier runs in this repository failed before runner allocation (`runner_id=0`, no recorded steps), which is infrastructure evidence rather than a Go test result.

## Next implementation target

After CI execution is available, use these cases to establish the current control-flow behavior, then address any failures in the executor. Keep label resolution procedure-scoped and ensure loop/handler continuation state is not leaked when a jump unwinds nested execution.
