# Development addendum — Environment cleanup Host lease handoffs

Date: 2026-12-09

## Change

Added `internal/interpreter/context_close_environment_handoff_test.go` with two three-pass teardown regressions:

1. A module Static Environment resource registers a Host lease cleanup callback while the Static Environment is being closed.
2. A module-variable Environment resource registers a Host lease cleanup callback while the module Environment is being closed.

In both cases the handed-off lease deliberately fails on its first retry and succeeds on the following pass.

## Required invariants covered

- A callback registered into an already-drained earlier cleanup phase is not executed recursively in the same Close pass.
- The context remains sealed and retryable after the back-edge is discovered.
- Static cleanup may complete and detach its registry entry, but its module parent and root remain alive while the handed-off Host lease is outstanding.
- Module-variable cleanup may complete and detach the module Environment, but the shared project root remains alive while the handed-off Host lease is outstanding.
- A failed Host lease retry is retained without replaying the original Environment object's Close callback.
- A later Close drains the lease and converges to a fully closed context.

## Validation status

- Test source committed to `main`.
- The test file was fetched back from GitHub and its final contents inspected.
- No Go compiler or test runner was invoked in this session. These regressions are pending CI execution; no passing result is claimed.

Required CI commands:

```sh
gofmt -w internal/interpreter/context_close_environment_handoff_test.go
go test ./internal/interpreter -run 'TestEvaluationContextClose(StaticEnvironmentHandoff|ModuleVariableHandoff)'
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Continue the callback-edge inventory from `SESSION_HANDOFF_2026-12-09_CLEANUP_DEPENDENCY_TOKENS.md`. The next useful target is a callback that registers an earlier-phase obligation and itself returns an error or panics, verifying that both the original retry and the newly handed-off obligation retain independent ownership without duplicate execution.
