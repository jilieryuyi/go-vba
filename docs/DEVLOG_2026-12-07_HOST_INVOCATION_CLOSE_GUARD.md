# EvaluationContext Close guard during Host ByRef invocation

Date: 2026-12-07

## Problem

`InvokePublicProcedureWithHostArgumentsContext` marks the context as being inside a Host ByRef invocation for the full callback/lease lifecycle. `EvaluationContext.Close` previously checked interpreter execution depth but did not check this Host-specific active flag. A Host adapter callback, including `HostArgumentLease.Release`, could therefore call `Close` while the outer Host invocation was still unwinding.

If that callback then returned a release error, the invocation boundary would retain the retry closure only after the nested `Close` had already marked the context closed. A closed context treats later `Close` calls as no-ops, so the retained lease cleanup could become permanently stranded.

## Change

`EvaluationContext.Close` now includes `hostArgumentInvocationActive` in its active-execution guard and returns `ErrResetDuringExecution` until the Host invocation boundary has fully returned. This preserves the existing invocation flag lifecycle and requires no new public state.

## Regression

`TestEvaluationContextCloseRejectsCallFromHostLeaseReleaseCallback` invokes a ByRef procedure whose lease release callback attempts to close its owner context. It asserts the nested Close is rejected, the context stays open, the lease release completes, and a subsequent Close after invocation succeeds.

## Commits

- Guard: `1f3d219885ef69a3f2cbd29967bdadf069bb1ad7`
- Regression test: `b01f5bca7069e06fa35eb19c5c06f9c824f8d473`

## Validation

No local gofmt, unit test, race, or vet result is claimed. GitHub Actions must be checked for an assigned runner and actual test steps.

CI follow-up: Actions run `47687530664` for main head `8e4f0c9d` completed with both Linux Go 1.23 tests and Windows native Automation jobs unassigned (`runner_id=0`, empty steps). No test command ran; this is an infrastructure allocation failure, not a code test result.
