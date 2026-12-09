# Development addendum — Class Instance Static registry synchronization

Date: 2026-12-09

## Finding

A Class Instance can have more than one active procedure invocation. The persistent Class Procedure Static registry was a plain Go map accessed by invocation-time lookup/creation and disposal-time enumeration/deletion. Two first-time invocations of different or identical Static procedures could therefore race while publishing scopes; disposal also needed a stable, race-free registry snapshot.

## Change

- Added a dedicated `staticLocalsMu` to `classInstance`.
- Centralized lookup and first publication in `classInstance.procedureStaticEnvironment`.
- Scope creation remains checked through `NewChildEnvironmentChecked`; failed creation is never published.
- Disposal snapshots keys under the registry mutex, but closes Environments without holding that mutex. Host/object cleanup callbacks therefore cannot deadlock by reentering Static registration.
- Registry entries are deleted only if they still refer to the Environment closed by that pass, protecting a callback-published replacement.
- Final pending-scope accounting reads the registry under the same mutex.

## Regression coverage

Added `TestClassInstanceProcedureStaticEnvironmentPublishesOneConcurrentScope`. Sixty-four concurrent first-touch lookups must all receive the same Environment, publish exactly one registry entry, and register exactly one child ownership edge on the fields Environment.

## Validation status

The implementation and regression test are committed. No local Go execution was available. CI results for the test commit must be checked; a successful race-enabled run remains desirable because the change addresses concurrent access.

## Concurrency boundary

The mutex protects the Static registry itself. Invocation/disposal exclusion remains governed by the existing Class Instance invocation and disposal lifecycle. No Office kernel behavior or host adapter contract was changed.

## CI observation

The regression-test commit `fd8bca1e6069b355fb5233277dee8541b64d6645` produced Go workflow run `48251749485` (run 18605). Both Go 1.23 jobs reported failure. The Jobs API returned `steps: null` and no log URLs, so the failure cause is not established. The test is not marked as passed; a local Go/race run or actionable CI logs are still required.
