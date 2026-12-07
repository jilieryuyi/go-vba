# 2026-12-08 — Preserve DispatchReference callback panic payloads

- Added DispatchReferenceCallbackPanicError with operation context and original panic payload.
- Refactored identity resolution so all normal validation errors remain ordinary errors while callback panics are typed and recoverable.
- Updated lifecycle validation to use completion-state panic detection, including panic(nil) under GODEBUG=panicnil=1.
- Added a regression test for nil identity callback panic.
- Validation remains pending because GitHub Actions jobs have not allocated runners (runner_id=0, no steps).
