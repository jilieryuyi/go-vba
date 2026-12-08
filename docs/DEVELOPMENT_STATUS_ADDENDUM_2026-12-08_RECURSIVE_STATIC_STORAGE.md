# Development status addendum — recursive Static storage (2026-12-08)

- [x] Add language-level test proving recursive activations share one procedure Static cell.
- [x] Verify Static value persists across subsequent top-level invocations.
- [x] Verify same-named Static locals in different procedures remain isolated.
- [x] Verify Static writes survive an error raised by the deepest recursive activation and remain visible to a later invocation.
- [x] Verify module-level and all-module Static resets are rejected during an active procedure call without invalidating the active persistent environment.
- [x] Verify class method Static locals persist within one instance but are isolated from another instance of the same class.
- [x] Cover nested `Class_Terminate` releasing another instance during context teardown without skipping snapshot entries or repeating termination.
- [x] Retain the EvaluationContext when `Class_Terminate` creates a new instance after the teardown snapshot; dispose it on a subsequent Close retry.
- [x] Cover nested object construction from `Class_Initialize` when the outer initializer fails; preserve the child as an independent context-owned instance for later teardown.
- [ ] Run focused Static-local tests- [ ] Run focused Static-local tests- [ ] Run focused Static-local tests on an allocated Go runner.
- [ ] Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 native Automation validation.

The tests are authored but execution is pending.
