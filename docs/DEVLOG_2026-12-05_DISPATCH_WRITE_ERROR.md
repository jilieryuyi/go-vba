## 2026-12-05 — Structured external ByRef write-back errors

- Added public `runtime.ErrDispatchReferenceWrite` so Host adapters can distinguish caller-reference write-back failures from their own invocation failures using `errors.Is`.
- `externalVariableReference.Write` now wraps declared-type conversion, object-assignment, and storage-proxy write errors with the sentinel while preserving the underlying cause and variable name.
- The typed `[out] Long` regression now asserts the structured error identity and confirms the caller's previous value remains unchanged after failed conversion.
- This does not add rollback: successful writes remain immediate, and a failed later host operation does not undo earlier successful ByRef writes.
- Go 1.23 CI still fails before runner execution (`steps=null`); no test pass is claimed.

---
