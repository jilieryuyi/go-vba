# Procedure Activation Ownership and Teardown

Status: runtime activation cleanup and return-value handoff are implemented; panic-path cleanup retry is implemented. Remaining lifecycle audits are listed below.

## Purpose

Environment.Close provides deterministic cleanup for values owned by a lexical environment. The interpreter must connect that primitive to procedure activation lifetime without invalidating returned objects, releasing caller-owned ByRef storage, or closing procedure-level Static storage.

This document defines the integration boundary. It does not claim that automatic activation teardown is implemented.

## Ownership rules

1. A procedure activation owns its ordinary local-variable environment.
2. A BindReference slot is an alias, not an owner. Closing the activation must never release the referenced caller variable.
3. Procedure parameters passed ByVal are activation-local values. Any native COM wrappers copied into the activation must have an independent owned reference.
4. A true ByRef parameter aliases caller storage. It must not be independently closed by the callee activation.
5. A function result is produced while the activation is alive. Before the activation closes, object references in the result must be transferred or independently cloned into a caller-owned result holder.
6. Ordinary Host objects retain their existing identity semantics. The ownership clone operation must only duplicate wrappers that implement the explicit native COM ownership contract.
7. Procedure Static locals outlive one activation. Their environment is owned by the module or class-instance lifetime, not by the activation.
8. Module variables, root variables, class fields, and EvaluationContext resources retain their respective longer-lived owners.

## Required exit protocol

The procedure executor should have one structured exit path covering normal completion, VBA runtime errors, control-flow exits, and Go panics:

1. Stop executing the activation and capture its outcome.
2. If the outcome is a Function result, create an independently owned result snapshot while the activation environment is still open. Do not shallow-copy an owned COM wrapper and then close its source.
3. Close the activation environment exactly once. Environment.Close is idempotent and retryable; cleanup errors must remain observable and must not silently replace the original VBA error.
4. Return the independently owned result to the caller. The caller becomes responsible for consuming or closing that temporary.
5. On an error outcome, preserve the original error and aggregate teardown failures (for example, with errors.Join) so neither failure is lost.
6. On panic, perform cleanup in a defer and preserve the established interpreter panic policy. Do not convert an arbitrary panic into a VBA error as part of this change.

The result handoff must be explicit in internal APIs. Avoid changing public Variant.Clone semantics or making every Variant copy implicitly AddRef a COM object.

## State and lifetime matrix

| Storage | Owner | Close when |
|---|---|---|
| Ordinary procedure locals | Activation Environment | Every activation exit |
| ByVal parameter storage | Activation Environment | Every activation exit |
| ByRef aliases | Caller Environment / Host reference | Never from callee teardown |
| Function result temporary | Caller after handoff | After the caller consumes it |
| Procedure Static locals | Module or class-instance Static environment | Module/context or instance teardown |
| Module variables | Module runtime | Module/context teardown |
| Class fields | Class instance | Instance release |
| Root variables | EvaluationContext | Context disposal |

## Implementation sequence

- [ ] Trace every procedure invocation path: ordinary calls, recursive calls, module-qualified calls, class methods, Property Get/Let/Set, and Host callbacks.
- [x] Function and Property Get object results are independently cloned before activation cleanup.
- [x] Each invocation closes its activation Environment on normal return, VBA runtime error, control-flow exit, and Go panic unwinding.
- [x] ByRef aliases remain borrowed; activation cleanup releases only cells owned by the activation.
- [x] Procedure Static storage remains outside the activation owner.
- [x] Failed activation cleanup is retained across panic unwinding and retried by EvaluationContext.Close.
- [ ] Audit every temporary owned argument/result path at call-site boundaries and define explicit disposal on all caller-side failures.
- [ ] Audit panic behavior when a Host Release/Close callback itself panics.
- [ ] Add/extend tests for recursive object-returning calls, discarded results, and cleanup failures on ordinary VBA error paths.
- [ ] Add leak-sensitive tests with fake owned COM wrappers for nested arrays and UDT fields, returned objects, discarded function results, recursive calls, ByRef aliases, and cleanup failures.
- [ ] Run focused tests, go test -race -count=1 ./..., go vet ./..., and Windows native Automation tests on runners that expose actual step logs.

## Acceptance invariants

- Every activation-owned native COM reference is released exactly once on exit, unless ownership is transferred to a caller result.
- A returned object remains usable after the callee activation closes.
- Closing a callee never closes caller-owned ByRef storage.
- Static and module values remain usable after an ordinary procedure returns.
- A failed Release remains retryable and its error is observable.
- A cleanup failure does not erase the original VBA runtime error.
- Ordinary Host object identity and current public Variant copy behavior remain unchanged.

## Current verification status

The repository has committed Environment ownership primitives and lifecycle tests, but automatic procedure-frame teardown is not yet integrated. The latest Actions run inspected during this task (47665348108) failed with both jobs reporting steps: null; this provides no evidence that formatting, compilation, or tests executed. A retry of failed jobs was requested, but no passing result is claimed.
