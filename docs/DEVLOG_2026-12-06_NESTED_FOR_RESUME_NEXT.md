# 2026-12-06 — Nested For Resume Next regression

## Scenario

A procedure-level error handler catches an undefined-variable error inside an If nested in an inner For, which itself is nested in an outer For. The handler executes Resume Next.

## Required behavior

- Skip only the failing assignment.
- Execute the remaining statements in the current inner-loop body once.
- Continue the remaining inner-loop iterations without restarting the enumerated work.
- Return to the outer loop and complete its remaining iterations.
- Leave the handler inactive after successful recovery.

The regression asserts four inner-tail executions and two outer-loop completions. Both loop control variables are declared explicitly to keep the test valid under Option Explicit.

## Validation

The test and documentation are committed. CI must execute the focused interpreter tests before this behavior is considered verified.
