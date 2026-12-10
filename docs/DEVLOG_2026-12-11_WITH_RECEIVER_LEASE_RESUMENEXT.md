# With receiver lease cleanup after a handled body failure

Added `TestWithPropertyGetReceiverReleasesLeaseWhenBodyFailsUnderResumeNext`.

The test uses a class Property Get that returns a host object implementing the runtime object-reference lease contract. The With body raises a VBA error while `On Error Resume Next` is active.

It verifies:
- the error is recorded with its original number, description, and source;
- execution continues after `End With`;
- the With receiver lease is released during scope unwinding;
- after the failed With, only the source variable and holder field retain the host object;
- all remaining references are balanced when the evaluation context closes;
- With, call, and execution state is restored.

This covers a lifecycle path distinct from normal With completion and receiver-evaluation failure: the receiver was successfully acquired, then the body failed and the language-level error handler resumed execution.

## Validation

The test was committed but not executed locally in this pass. CI status is checked independently; no passing test result is claimed until the jobs report success.
