# P10-14 — Expose retryable Host cleanup state

Date: 2026-12-09

## Change

Added the exported interpreter sentinel `ErrHostCleanupPending`. Callers can now use `errors.Is(err, interpreter.ErrHostCleanupPending)` to distinguish a retryable context teardown from unrelated runtime failures.

`EvaluationContext.Close` returns this sentinel whenever a pre-class Host cleanup callback fails or transfers fresh work into a Host cleanup queue. The original callback errors remain in the joined error chain.

## Regression coverage

Added `TestEvaluationContextPreClassCleanupQueuesGateClassTermination`. It exercises all three pre-class queues:

- Host ByRef lease cleanup
- Host enumerator cleanup
- Rejected Host argument transaction cleanup

Each subtest injects a transient failure and verifies that `Class_Terminate` is not invoked and the instance remains registered. A second `Close` retries the obligation, then terminates and disposes the instance exactly once.

## Commits

- API sentinel: `c22887f`
- Cross-queue lifecycle regression tests: `71b2756`

## Verification

The GitHub commit-status endpoint currently returns no status records and the push workflow lookup returns no runs for `71b2756`. The new tests have not been executed in this environment. Build/test status is therefore unverified; do not treat this batch as CI-passing.
