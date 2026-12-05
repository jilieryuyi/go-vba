# Interpreter Execution Error Mapping

GoVBA keeps language-level error representation in internal/runtime and
execution-specific failure classification in internal/interpreter.

## Mapping table

| Interpreter failure | VBA error | Description |
|---|---:|---|
| Procedure call depth exceeded | 28 | Out of stack space |
| Unknown Sub/Function | 35 | Sub or Function not defined |

## Execution flow

The Execute statement dispatcher applies the following sequence when a
statement fails:

1. Attach the statement source span and current procedure call-stack snapshot.
2. Convert interpreter-specific failures through MapExecutionError.
3. Update the context's Err object from the same mapped RuntimeError.
4. Apply the current On Error Resume Next or On Error GoTo policy.
5. Return the mapped RuntimeError if no active handler consumes the failure.

The Err-state recorder uses MapExecutionError as well, so Err.Number and the
error returned to the embedding caller share the same classification.

MapExecutionError uses the Runtime HostError boundary. It does not make the
runtime package depend on interpreter internals. Existing RuntimeError source
metadata is retained; GoVBA is used as a fallback source only when none exists.
The standard description comes from the Runtime VBA error catalog.

## Resume without an active error

Executing `Resume`, `Resume Next`, or `Resume label` without an active error now raises VBA runtime error 20 (`Resume without error`) rather than returning the interpreter's generic unsupported-statement error. The error is mapped through the shared runtime error catalog, so the normal procedure-level `On Error` policy can handle it and `Err.Number` reports 20. This is distinct from a valid Resume, which clears the active Err state and resumes at the saved fault statement, its successor, or the selected label.

## Procedure-level On Error policy

The parser recognizes the reserved `On Error GoTo -1` form separately from a label target. The interpreter currently routes it through the procedure-level disable/reset path: clear the current Err properties, disable the current handler policy, and leave the active-handler state. `On Error GoTo 0` continues to disable the handler as before. Both forms are distinct from `Resume`, which clears the handled error and resumes at the saved failing statement, its successor, or a named label.

The policy is activation-scoped: a called procedure starts with its own disabled handler state, and an unhandled nested error can propagate to the caller's enabled, inactive handler. Microsoft VBA reference-environment differential tests remain outstanding.

## Resume Next across nested blocks

When an error occurs inside a nested executable block (for example, an `If` body) while the procedure-level `On Error GoTo label` handler is enabled, the interpreter preserves the unexecuted tail of each enclosing block as the error unwinds. A handler's `Resume Next` replays those tails in inner-to-outer order before continuing after the enclosing statement. `Resume label` transfers to the named procedure label and discards the saved nested continuation. Current limitation: a plain `Resume` after a nested-block failure retries the enclosing AST statement; exact source-line retry within a nested block (without repeating earlier side effects in that block) remains open work and is not claimed as complete.

This preserves the distinction between a same-procedure nested block failure and an unhandled error returned from a called procedure: the latter resumes at the caller's call statement boundary, as required by the VBA Resume rules. Regression coverage exercises two nested `If` blocks and verifies that inner, middle, and outer successor statements execute in order.

## Errors raised while replaying a saved continuation

A nested-block continuation is itself executed through the normal statement-list executor. If another statement in that saved tail fails, its still-unexecuted suffix is captured as a fresh continuation and the procedure's enabled, inactive handler can run again. A subsequent `Resume Next` advances past the second fault while preserving the remaining tail. This avoids silently dropping statements after a second failure during recovery.

## Coverage boundary

This integration covers errors that pass through EvaluationContext.Execute's
statement dispatcher and Err-state update path. It does not yet claim complete
coverage of host callbacks, asynchronous event delivery, every class-property
accessor path, or every public API that can return an error without going
through Execute. Those boundaries must be connected and tested separately.
