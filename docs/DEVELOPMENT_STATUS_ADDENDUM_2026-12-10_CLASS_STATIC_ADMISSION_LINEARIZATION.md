# Development status addendum — Class Static admission linearization

Date: 2026-12-10

## Change

Closed a lifecycle race between first-touch class procedure Static creation and instance disposal.

Previously, `procedureStaticEnvironment` checked `disposed` / `disposing` under `referenceMu`, released that lock, and only then acquired `staticLocalsMu`. Disposal could set `disposing` and take its Static teardown snapshot in that gap. A caller that had passed the earlier check could then publish a new Static Environment after the teardown snapshot.

The admission path now keeps `referenceMu` held until it acquires `staticLocalsMu`, then releases `referenceMu` while continuing under the registry lock. This matches disposal's lock order and gives the publication a clear linearization point:

- If Static admission wins, the new scope is visible to disposal's registry snapshot.
- If disposal wins, the caller observes the lifecycle state and receives `ErrObjectDisposed`.
- The permitted `Class_Terminate` path remains admitted while its termination permit is active.

Added `TestConcurrentFirstTouchStaticAdmissionAndDisposalIsLinearized`, which repeatedly races first-touch Static registration against disposal and requires the instance to finish disposed without a leaked field or Static scope. Added `TestClassStaticAdmissionRemainsAvailableUnderTerminationPermit` to protect the intentional exception: a running `Class_Terminate` callback may still access its own procedure Static storage before teardown closes it.

## Commits

- `a2674d6c211cdd9653e35fc6968dd5ea3f4edca0` — serialize admission and registry publication.
- `bb51936da09a68cb603b49d87cf5d4141e7d9e1d` — concurrent first-touch regression.
- `8b39cf5f1213d959b4ae6e0d99d25c948d30610a` — verify Static admission remains available under the Class_Terminate permit.

## Verification

The regression is committed but has not yet been validated by a successful Go runner. The previous Actions run had two jobs fail before runner allocation (`runner_id=0`, empty step lists); that result is infrastructure failure, not evidence of a source test failure or a passing test suite. Required checks remain:

- `gofmt`
- focused interpreter tests
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Windows native Automation tests

## Next

Continue auditing class-instance lifecycle lock ordering, especially every path that touches `referenceMu`, `staticLocalsMu`, and `fields`. Add deterministic interleaving coverage where a test can control the admission boundary without relying on scheduler timing. Preserve retryable cleanup semantics and do not close parent Environments while child Static cleanup remains pending.
