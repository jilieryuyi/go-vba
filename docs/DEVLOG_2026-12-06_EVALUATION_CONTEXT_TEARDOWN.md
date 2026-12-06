# Development Log: EvaluationContext Teardown

Date: 2026-12-06

## Problem

COM ownership cleanup had been improved for procedure activation frames, class instance fields, and module Static environments, but the project-level EvaluationContext had no unified deterministic shutdown operation. A caller could release local resources while leaving module variables, global procedure Static storage, or open VBA streams alive.

## Implemented

- Added `EvaluationContext.Close()`.
- Rejects shutdown while this context or its shared project execution coordinator has active procedure/statement execution.
- Closes open file streams through the existing retry-aware `CloseAllFiles` API.
- Releases module Static environments, module variable environments, non-module procedure Static environments, project/root variables, and the current variable environment.
- Deduplicates Environment pointers so aliases/shared references are not closed twice in one teardown attempt.
- Preserves failed environments and open streams for a later retry. Independent cleanup continues after an individual failure.
- Makes teardown terminal once started: key evaluation, declaration, registration, variable-reference, module-execution, and cross-project procedure APIs reject new work with `ErrEvaluationContextClosed`.
- Adds regression tests for success, idempotence, COM Release retry, shared Environment pointers, and rejection during active execution.

## Ownership boundaries not yet solved

- A referenced project context is not transitively closed. Each EvaluationContext remains independently owned and must be closed by its owner.
- GoVBA class instances still use explicit `ReleaseObject`. Context-wide tracking and safe Class_Terminate execution during teardown remain future work.
- This does not yet define a full host-adapter shutdown contract for externally owned COM objects or callbacks.

## Validation

Regression tests were added in `internal/interpreter/context_lifecycle_test.go`. GitHub Actions currently reports failure for both Linux and Windows jobs, but the available API response contains no job steps or logs. No claim of passing tests is made. Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` in a Go 1.23 environment before treating this change as validated.

## Next work

1. Validate compilation and tests in an environment with Go 1.23.
2. Design context-owned class-instance tracking. Teardown must invoke `Class_Terminate` exactly once, permit only internal teardown execution while public entry points remain sealed, and retain failed instances for retry.
3. Keep referenced project contexts independently disposable; do not silently assume ownership of the project-reference graph.
4. Audit host adapters, event subscriptions, and externally owned Automation references for explicit ownership transfer and shutdown.
