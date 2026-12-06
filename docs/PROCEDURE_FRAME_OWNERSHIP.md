# Procedure Activation Ownership and Teardown

Status: automatic activation cleanup, Function/Property Get return-value cloning, and panic-path cleanup retry are implemented. See the Host argument ownership devlog for the separate adapter-call temporary lifecycle.

## Ownership rules

1. A procedure activation owns its ordinary local-variable Environment.
2. A BindReference parameter is a borrowed alias. Closing the activation must not release caller-owned storage.
3. ByVal parameter snapshots are owned by the activation and released when it exits.
4. Function and Property Get object results are cloned into an independent result graph before the activation closes.
5. Ordinary Host objects preserve identity; only explicit native COM ownership contracts create/release independent references.
6. Procedure Static locals outlive one activation and are owned by module, class-instance, or context lifetime.
7. Module variables, class fields, root variables, and context resources retain their respective longer-lived owners.

## Invocation exit behavior

- Every procedure invocation creates an activation Environment and defers its Close.
- Normal completion, VBA runtime errors, matching Exit signals, and Go panic unwinding all pass through the activation cleanup.
- A returned Function/Property Get value is cloned before the activation cleanup runs.
- Cleanup errors are joined with the normal returned error.
- If Close fails while a Go panic is unwinding, the activation Environment is retained in EvaluationContext.pendingFrameCleanup. The original panic continues unchanged.
- EvaluationContext.Close retries retained activation cleanup before closing parent environments. Successful frames are detached; failed frames remain retryable.

## Acceptance invariants

- Activation-owned native COM references are released exactly once unless ownership is transferred to a caller result.
- Returned objects remain usable after the callee activation closes.
- Closing a callee never closes caller-owned ByRef storage.
- Static and module values remain usable after an ordinary procedure returns.
- Failed Release operations remain retryable and observable.
- Cleanup failures do not erase the original VBA runtime error or replace an in-flight Go panic.

## Remaining verification

- [ ] Test recursive object-returning calls and discarded function results.
- [ ] Test cleanup failures on ordinary VBA error and Resume Next paths.
- [ ] Run focused tests, go test -race -count=1 ./..., go vet ./..., and Windows native Automation tests on runners that expose actual job steps and logs.

## Current verification status

Implementation and regression tests are committed, but the latest observed Actions run for the related ownership workstream returned both jobs as failed with steps:null; log retrieval was unavailable. This is not evidence of test success or a diagnosed code failure. No passing status is claimed.
