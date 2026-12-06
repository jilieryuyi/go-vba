# 2026-12-06 — Exit Do through nested With inside For Each

## Change

Added `TestExitDoInsideNestedWithForEachRestoresReceiversAndEnumerator`.

The regression places a Do loop inside a For Each body and nests two With receivers inside the Do. `Exit Do` is issued from the innermost With scope. Assertions verify that:
- both With receiver scopes are unwound before the next statement;
- the enclosing For Each remains active and visits all three elements;
- each receiver is updated exactly once per enumerated item;
- execution continues after the For Each;
- With value and storage-cell stacks are empty at completion;
- the custom enumerator is initialized only once.

## Validation

The test is committed but not executed in this environment. Recent Actions runs have failed before runner allocation and expose no test steps/logs. Do not treat this as a passing test until a runner executes it.

## Architecture

This is interpreter control-flow coverage only. VBA execution remains in GoVBA; Office object-model services remain Host Adapter responsibilities and integrate with the existing Go Office kernel.
