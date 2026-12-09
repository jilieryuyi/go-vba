# Context Close During Active Host ByRef Recovery

Date: 2026-12-09

## Coverage added

Added `internal/interpreter/context_close_active_byref_recovery_test.go` with
`TestContextCloseRetainsClassWhileHostByRefRecoveryIsActive`.

The test constructs a real class instance with a one-shot `Class_Terminate`
marker and starts a Host ByRef compensation whose Host write callback is held
open by synchronization channels. While that callback is active, it calls
`EvaluationContext.Close` and verifies:

- Close reports both the active ByRef recovery barrier and pending class cleanup.
- The context remains open and the class instance remains registered.
- The class field environment remains attached and the instance is not disposed.
- `Class_Terminate` has not run before the Host restoration callback completes.

After allowing the Host callback to finish, the test retries `Context.Close`.
It verifies that the restored Host value is correct, the class is disposed and
unregistered, `Class_Terminate` runs exactly once, and a further Close is
idempotent.

This adds cross-layer coverage for the interaction between the context cleanup
state machine and the per-instance Host ByRef recovery shutdown barrier. It is
complementary to the final-reference Lease test: here Context.Close, rather than
a final object lease, owns the disposal attempt.

## Validation status

The test file was fetched back from GitHub after creation. It has not been
executed locally or by GitHub Actions in this environment.

The latest known Actions run for the preceding test batch
(`48334874794`) failed before runner allocation: both jobs reported
`runner_id: 0` and zero steps. This is not evidence of a Go test failure, but
it also provides no passing test result. The new commit should be checked for
the same runner-startup issue.
