# Context Close: multi-instance Host ByRef recovery retry

Added `TestContextCloseRetriesEveryClassByRefRecoveryAfterFailures`.

The regression constructs two class instances whose `Class_Terminate` callbacks each publish an independent Host ByRef restore obligation. The first Close attempts both obligations and receives two independent Host write failures. The test verifies that both class instances and both failed tasks remain registered, and that neither Host destination is modified by a failed restore.

It then calls the public `EvaluationContext.RetryHostByRefCompensations` API once. Both instance-owned tasks must be retried, both original values must be restored, and each destination must observe exactly two attempts (one failure and one success). A final Close must complete without replaying either `Class_Terminate` callback.

This pins down the batch contract for context-level recovery: a failure in one instance must not short-circuit attempts for later instances, and a successful retry must discharge all retained obligations before dependent teardown proceeds.

Commit: `5b762b460b0d58913892072a76970fc5a7db5590`.

Validation note: the GitHub integration can create commits but does not execute Go tests. No passing test or CI result is claimed for this change.
