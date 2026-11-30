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

## Coverage boundary

This integration covers errors that pass through EvaluationContext.Execute's
statement dispatcher and Err-state update path. It does not yet claim complete
coverage of host callbacks, asynchronous event delivery, every class-property
accessor path, or every public API that can return an error without going
through Execute. Those boundaries must be connected and tested separately.
