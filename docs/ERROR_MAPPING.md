# Interpreter Execution Error Mapping

GoVBA separates language-level runtime error representation from interpreter
implementation details. The internal/runtime package owns RuntimeError,
HostError, the VBA error catalog, and generic Go-error classification.
The internal/interpreter package owns execution-specific failures such as
unknown procedures and procedure call-depth exhaustion.

The interpreter MapExecutionError function is the package boundary between
these layers:

| Interpreter failure | VBA error | Description |
|---|---:|---|
| Procedure call depth exceeded | 28 | Out of stack space |
| Unknown Sub/Function | 35 | Sub or Function not defined |

Existing runtime.RuntimeError and runtime.HostError metadata is preserved
through runtime.MapError. Other errors continue through the runtime's generic
classification rules.

This helper does not by itself change every internal execution return path.
Callers that expose an execution failure to VBA-facing Err state, an Office
Host Adapter, or an external API should use this conversion at that boundary.
The interpreter remains independent of any particular Office kernel.
