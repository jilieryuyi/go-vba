## 2026-12-05 — HRESULT-only external dispatch error mapping

- Added TestExternalHRESULTErrorMapsIntoVBAHandler with an external dispatch adapter returning runtime.NewHRESULTError(-2147352571, cause), the signed DISP_E_TYPEMISMATCH HRESULT.
- The parsed VBA procedure catches the host error with On Error GoTo, reads Err.Number and Err.Description, then resumes execution.
- The expected VBA mapping is error 13 (Type mismatch), proving an adapter can preserve a native HRESULT without pre-classifying it as a VBA error.
- The existing runtime classifier already maps recognized HRESULTs; this test covers the complete external-dispatch-to-Err path.
- Execution remains unverified because GitHub Actions jobs currently fail before runner allocation.

---
