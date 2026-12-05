## 2026-12-05 — Optional external [out] omission semantics

- Added `TestOptionalExternalOutParameterPreservesOmissionSemantics`: both an omitted Optional `[out]` slot and an explicit `Missing` remain `Missing` at the dispatch boundary and carry no caller reference.
- Added `TestSuppliedOptionalExternalOutParameterRetainsWritebackReference`: a supplied Optional `[out] ByRef` argument is write-only on entry (`Empty`) and retains its live caller reference.
- These tests distinguish omitted Optional storage from a supplied output target without exposing stale caller values to the adapter.
- Test execution remains unverified because the latest Go 1.23 Actions job failed before runner steps (`steps=null`).
- Next: extend the same semantics through parsed VBA source and `On Error Resume Next`, then validate type-library output conversion/error mapping.

---
