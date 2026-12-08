# P10-12 — Retain dependent context resources during class recovery

Date: 2026-12-09

## Problem

`EvaluationContext.Close` attempted class disposal but continued closing project/module environments even when one or more class instances remained registered. A pending or active Host ByRef compensation causes `classInstance.dispose` to reject shutdown. Closing the dependent environment graph in that same pass could invalidate resources needed by a later recovery retry.

## Change

After the reverse-construction-order class disposal pass, `Close` now checks the live class-instance registry. If any instance remains, it returns the accumulated errors plus a retry instruction before closing project files, retained value/activation cleanup, module/static environments, or project/current environments. The context remains sealed and retryable; the next `Close` takes a fresh snapshot.

## Regression test

`TestEvaluationContextRetainsDependentEnvironmentsWhileClassRecoveryIsPending` registers an instance with a pending recovery obligation and a project environment owning a tracked object reference. It verifies that the first `Close` preserves both the instance field environment and project reference, then clears the simulated recovery obligation and verifies a subsequent `Close` finishes disposal and releases the project reference exactly once.

## Commits

- Implementation: `d1a1b76`
- Test: `bafb338`
- Status: `22ebe7a`
- Handoff: `cdb4c08`

## Verification

CI run `48128412559` reports both Go 1.23 jobs failed, but both job records have `steps=null` and `logs_url=null`. No compiler/test output is available. Do not treat this as a passing verification or infer a source failure.
