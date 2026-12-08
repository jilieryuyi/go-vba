# P10-13 — Gate class teardown on pre-class Host cleanup

Date: 2026-12-09

## Change

`EvaluationContext.Close` drains Host ByRef lease, Host enumerator, and rejected transaction cleanup queues before class disposal. Previously, a failed callback was retained but teardown still proceeded into Class_Terminate and object/environment cleanup. This could release resources while an external lease or adapter transaction remained active.

Close now returns before class disposal when any pre-class callback failed or any new pre-class obligation was registered during callback execution. A subsequent Close retries the retained work first.

## Regression test

`TestEvaluationContextDefersClassTerminationUntilHostLeaseCleanupSucceeds` injects one transient lease-release failure, verifies the class instance remains untouched, then verifies a second Close retries the lease and completes class/context disposal.

## Commits

- Guard: `debac725`
- Test: `77f2ebc`
- Fixture correction: `f4ff716`

## Verification

CI run `48128916382` reports both Go 1.23 jobs failed, but `steps` and `logs_url` are absent. No compiler/test output is available; verification remains inconclusive.
