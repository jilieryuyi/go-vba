# Procedure Activation Cleanup: Panic-Safe Retry

Date: 2026-12-06

## Existing activation lifecycle confirmed

A repository audit found that the core activation cleanup had already been integrated in `invokeProcedureDeclaration`:

- Each invocation creates a child `Environment` for parameters and local variables.
- `Environment.Close` is deferred for normal returns, VBA runtime errors, control-flow exits, and Go panic unwinding.
- Function and Property Get results are copied through `runtime.CloneOwnedObjectReferences` before the activation closes.
- ByRef parameters bind caller-owned cells; `Environment.Close` only releases cells whose `ownerEnvironment` is the activation.
- Procedure Static storage is the activation's parent environment and therefore is not closed with the activation.

The previous handoff note that automatic frame cleanup remained unintegrated was stale. This change corrects the remaining panic-specific cleanup gap rather than duplicating the already-present lifecycle implementation.

## Gap fixed

The deferred cleanup previously joined `frame.Close()` into the named return error. That works when a procedure returns normally or with a VBA error. During a Go panic, however, the panic continues unwinding and the named return value is never observed. If a host COM `Release` failed at that moment, the frame retained the failed reference for retry, but the frame itself became unreachable.

The invocation defer now registers a frame whose cleanup failed in `EvaluationContext.pendingFrameCleanup` before allowing the panic to continue. The original panic value and propagation policy remain unchanged.

`EvaluationContext.Close` retries those retained activation environments before closing module and project parent environments. Successful frames are removed; frames whose Release still fails remain attached for another `Close` attempt. The pending list is cleared only after successful context teardown.

## Regression coverage

- `TestProcedureFrameReleasesByValObjectWhenBuiltinPanics` verifies that a ByVal COM object parameter is released during panic unwinding, the caller's reference remains live, the original panic is preserved, and execution state is restored.
- `TestProcedureFrameCleanupFailureDuringPanicIsRetriedByContextClose` injects a one-shot Release failure during panic cleanup and verifies that context teardown retries the retained activation before releasing the caller's source variable.

## Verification

- Commits: `13772071` (panic cleanup regression), `c4810f1e` (retain failed activation cleanup), `09e222ac` (retry retained frames during context close), `4f717e8c` (Release-failure retry regression).
- GitHub Actions run `47665831807` completed with both jobs failing and `steps: null`; log retrieval returned `BlobNotFound`. A retry of failed jobs was requested. No test pass is claimed.
- Required follow-up: run `gofmt`, `go test -race -count=1 ./...`, and `go vet ./...` on a usable runner; then inspect Windows native Automation coverage. In particular, audit panic behavior if the host's `Close` callback itself panics, and ensure temporary owned argument values created before activation entry have a documented caller-side disposal path.
