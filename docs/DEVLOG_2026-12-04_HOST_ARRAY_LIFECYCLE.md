# 2026-12-04 — Host ByRef array lifecycle integration coverage

- Commit 5e6bd78 adds direct integration coverage for `InvokePublicProcedureWithHostArguments` with Host-owned ByRef arrays:
  - A procedure mutates two elements and the Host reference receives one staged writeback.
  - Two ByRef array parameters with the same stable reference identity share one stage, observe each other's element mutations, and write back once.
  - A failed Host write triggers restoration of the original array value.
- Commit 5708c20 corrects the tests to use the runtime's declared `SetArrayAt` API.
- These tests are committed but not locally executed. The latest Actions run (47368821660) reports failure with runner_id=0 and no steps, indicating no runner was allocated; this is not evidence of a Go test assertion or compilation failure.
- Follow-up: run the suite in an environment with a working Go runner; then expand coverage to non-zero/multidimensional bounds and ReDim/Erase behavior through Host references.
