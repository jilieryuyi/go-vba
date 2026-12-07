# 2026-12-08 — Contain AutomationReference host callback panics

## Problem

AutomationReference is an adapter-facing storage contract. Its Read and Write methods are external callbacks, but the Windows native ByRef bridge invoked them directly. A host panic could therefore unwind through native ByRef construction, synchronization, or cleanup instead of becoming a runtime error.

## Changes

- Added AutomationReferenceCallbackPanicError, retaining the operation name and original panic payload.
- Added guarded readAutomationReference and writeAutomationReference helpers. They use an explicit completion flag, so panic(nil) is detected as well as non-nil panic values.
- Routed ByRef reads during AutomationValue validation/conversion and native ByRef initial snapshot construction through the guarded read helper.
- Routed native ByRef staged-cell writes and cleanup-time zeroing writes through the guarded write helper.
- Kept write panics as errors at the boundary. A host write may have mutated storage before panicking; existing ByRef retry/cleanup ownership remains responsible for resolving the partially completed operation.

## Regression coverage

Regression coverage includes TestAutomationReferenceCallbacksContainPanics and TestAutomationValueByRefContainsHostReadCallbackPanic:
- non-error payload preservation for Read;
- errors.As classification and errors.Is unwrapping for an error-valued Write panic;
- detection of panic(nil) from both Read and Write;
- safe error formatting when the panic payload implements a panicking String method.

## Validation status

The code and regression tests are committed. This environment did not execute gofmt, go test ./..., go test -race ./..., go vet ./..., or Windows native Automation tests. CI runner allocation has recently failed with runner_id=0 and empty job steps; those runs are infrastructure failures, not test results.

## Follow-up — safe diagnostics across Automation clone and cleanup failures

- Reused describeAutomationPanicValue for AutomationResourceCleanupPanicError and AutomationPanicError.
- Prevented a hostile panic payload String method from causing a second panic while reporting native Release/cleanup or Automation clone failures.
- Added TestAutomationResourceCleanupPanicErrorFormattingCannotRepanic and TestAutomationClonePanicErrorFormattingCannotRepanic.
- Validation remains pending: CI runner allocation has repeatedly failed before job steps start; no local Go toolchain was run in this environment.

## Interpreter boundary follow-up — callback panic containment

- Added InterpreterCallbackPanicError and a defensive panic-payload formatter for interpreter/Host callback diagnostics.
- Context cleanup callbacks now use completion flags around recover, correctly classifying panic(nil) even with GODEBUG=panicnil=1.
- Host ByRef identity callbacks and transactional adapter write-back now use completion flags and preserve panic payloads, including nil.
- Host capability, adapter, and invocation panic errors no longer format untrusted panic payloads directly.
- Added tests for hostile Stringer payloads, cleanup callback panic(nil), Host adapter panic(nil), and a subprocess with GODEBUG=panicnil=1.
- Validation remains pending until an allocated CI runner or local Go toolchain is available.

## Procedure-scope cleanup follow-up

- Hardened pending object-reference clone cleanup retries with completion-flag panic detection.
- A cleanup callback that panics with nil is now converted into a retryable InterpreterCallbackPanicError rather than being mistaken for a successful cleanup.
- Reused the interpreter's defensive panic-payload formatter so hostile Stringer payloads cannot trigger a second panic during cleanup diagnostics.
- Added an explicit nil-payload diagnostic regression test.

## Object-reference callback panic containment

- Extended completion-flag panic detection to the interpreter's shared object-reference AddRef and Release boundaries.
- Clone/AddRef callback panics and Release callback panics, including `panic(nil)` under `GODEBUG=panicnil=1`, are now represented as `InterpreterCallbackPanicError` values with operation-specific diagnostics.
- Added direct regression coverage and subprocess compatibility coverage for both callback directions.
- This protects environment declaration/assignment, temporary argument cleanup, returned-object retention, and procedure-frame teardown paths that share these helpers.

## Procedure activation cleanup integration regression

- Added an end-to-end procedure invocation test where a ByVal object's Release callback panics with nil while the procedure is already unwinding an unrelated Host panic.
- The test asserts that the original procedure panic remains the propagated value, the failed activation Environment is retained in `pendingFrameCleanup`, call/execute depths and the caller's call stack are restored, and a later EvaluationContext.Close retries the exact activation cleanup before releasing the caller's source slot.
- This exercises the full ownership path rather than only testing the shared AddRef/Release boundary in isolation.

## panic(nil) at the full procedure-activation boundary

- Added `TestProcedureFramePanicNilReleaseIsRetriedByContextClose` to `internal/interpreter/procedure_frame_panic_cleanup_retry_test.go`.
- The procedure body first propagates an unrelated Host panic; during activation unwind, the ByVal object's first Release panics with nil.
- The regression asserts that the original Host panic remains observable, the activation Environment is retained for retry, interpreter call/execute state is restored, and a later context Close retries activation cleanup before releasing the caller-owned reference.
- The test checks the full three-attempt ownership sequence: failed activation Release, successful activation retry, successful caller-slot Release.

## Procedure panic restores the complete caller activation snapshot

- Added `TestProcedurePanicRestoresCallerResumeAndStaticActivationState` in `internal/interpreter/procedure_frame_panic_cleanup_test.go`.
- The caller starts with a non-empty Resume Next continuation and its own Static-local activation context. The callee installs a different `On Error GoTo` handler and then triggers an unexpected Host panic.
- The regression verifies that unwinding restores the caller's Resume mode and continuation metadata, Static-local environment and Static flag, module/variable scope, module options, local call stack, execute depth, and shared project coordinator depth.
- This complements the resource-release retry tests by checking interpreter control state isolation at the procedure boundary.

## Nested class invocation preserves the enclosing Me after panic

- Added `TestNestedClassMethodPanicRestoresEnclosingMe` in `internal/interpreter/class_me_test.go`.
- An outer class method invokes an inner class method that panics. A host builtin recovers at the nested boundary and verifies that `currentObject` has already returned to the outer instance.
- The outer method then reads its own field through `Me`; the test also checks that the top-level object, variable environment, call depth, execute depth, and call stack are restored.
- This exercises the existing panic-safe restoration in `classInstance.invokeBound` across a genuinely nested class call rather than only inspecting saved context fields.
