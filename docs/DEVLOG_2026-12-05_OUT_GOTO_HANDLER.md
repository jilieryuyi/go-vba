## 2026-12-05 — External output write failure through On Error GoTo

- Added TestExternalOutWritebackFailureFlowsThroughVBAOnErrorGoToHandler using a real parsed VBA procedure and the existing failing `[out] Long ByRef` host adapter.
- The procedure installs `On Error GoTo Handler`, calls the external member, captures `Err.Number` in the handler, and executes `Resume Next`.
- The resumed continuation increments the caller's original typed Long from 7 to 8; the handler observes VBA error 13; the error handler is inactive after completion.
- This complements the existing `On Error Resume Next` integration test and covers label-based recovery across the external Automation dispatch boundary.
- Test execution remains unverified because GitHub Actions jobs have failed before runner allocation with no steps/logs.
- Next: test host-originated `runtime.HostError` metadata (number/source/description) through the same handler path, then audit property-get return dispatch.

---
