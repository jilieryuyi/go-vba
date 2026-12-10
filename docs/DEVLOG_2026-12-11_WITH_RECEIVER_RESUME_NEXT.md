# Resume Next after With receiver evaluation failure

Added `TestWithReceiverFailureUnderResumeNextSkipsBodyAndContinues`.

The test executes a VBA block that enables `On Error Resume Next`, then attempts a `With` whose receiver function returns a sentinel error. It verifies the receiver is evaluated once, the body is never entered, the following statement executes, and the With/call/execution stacks are restored.

This complements the nested Property Get failure tests:
- direct nested receiver evaluation failure is propagated when no handler is active;
- an intermediate Property Get failure short-circuits later receiver segments;
- with Resume Next active, a failed receiver does not enter the body and execution advances to the following statement.

## Validation

The regression test is committed but was not run locally in this pass. CI results must be checked separately; no success is claimed until the relevant jobs complete successfully.
