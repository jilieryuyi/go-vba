## 2026-12-05 — External [out] write-back failure through VBA Resume Next

- Added `TestExternalOutWritebackFailureFlowsThroughVBAResumeNext`, which parses and executes a real VBA procedure with `On Error Resume Next` around an external Type Library `[out] Long ByRef` call.
- The fake Host adapter attempts to write a non-numeric String through the caller's typed Long reference. The write fails with `runtime.ErrDispatchReferenceWrite`; the original caller value remains 7.
- VBA receives the runtime error through `Err.Number` (type mismatch, 13), continues after the failed dispatch, and increments the unchanged result to 8. This verifies the failure crosses the Host adapter boundary and participates in normal VBA statement-level error handling.
- This is committed regression coverage only. No local gofmt/compile/test/race/vet run is claimed; recent GitHub Actions jobs have failed before allocating a runner (`runner_id=0`, no steps/logs).
- Next: cover the same failure under `On Error GoTo` with `Resume Next`, and cover multi-output calls where an earlier successful ByRef write remains visible if a later output write fails.

---
