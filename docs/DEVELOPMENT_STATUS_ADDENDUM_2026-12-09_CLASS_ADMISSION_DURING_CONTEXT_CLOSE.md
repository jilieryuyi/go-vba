# Class Admission After Context Shutdown Begins

Date: 2026-12-09

## Finding

A failed `EvaluationContext.Close` intentionally leaves the context in its
retryable `closing` state. Individual class disposal attempts reset the
instance-local `disposing` flag when they return an in-progress error. Before
this change, the class invocation and WithEvents commit admission gates checked
instance disposal state but did not consistently reject a new external
operation merely because its owning context had already begun closing.

That allowed a failed Close pass to retain an instance for retry while still
leaving a gap for fresh external work to enter.

## Changes

- `classInstance.beginInvocationWithTerminationPermit` now rejects new
  external invocations once the owning context is closing.
- The existing teardown exception is preserved when
  `teardownDepth > 0`.
- Internal calls made by the instance's own `Class_Terminate` remain admitted,
  preserving lifecycle callback behavior.
- `beginWithEventsBinding` now acquires a lifecycle pin before adapter subscription
  preparation begins, preventing Context.Close from overtaking the preparation
  phase before the narrower assignment commit pin is acquired.
- The binding reservation releases its pin on every normal/rollback path.
- `beginWithEventsCommit` applies the same context-closing admission rule.
- Extended
  `TestContextCloseRetainsClassWhileWithEventsCommitIsActive` to prove that,
  after the first Close is blocked, neither a new external invocation nor a new
  WithEvents binding or commit can enter, while the already-active binding and
  commit pins can drain and a later Close can finish.

## Validation

The changes were committed to `main` and the touched files were fetched back
from GitHub. No local Go test, race, vet, or gofmt execution is claimed here.
Actions runs triggered by the runtime, WithEvents, and regression-test commits
include `48336010283`, `48336024983`, `48336032581`, and the latest regression
run `48336513840`. Both jobs in each inspected run failed before runner
allocation (`runner_id: 0`, zero steps). No Go test, race, vet, or formatting
step executed. This is an infrastructure failure, not a
code-level test failure and not evidence that the changes pass. The test file
and both production files were fetched back from GitHub for content verification.
