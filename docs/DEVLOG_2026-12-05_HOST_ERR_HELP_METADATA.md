## 2026-12-05 — Host HelpFile/HelpContext through VBA Err

- Extended TestExternalHostErrorMetadataFlowsThroughVBAHandler to capture Err.HelpFile and Err.HelpContext in the parsed VBA handler in addition to Number, Description, and Source.
- The HostError supplied office-help.chm and help context 73; the test now asserts both values survive the external dispatch and On Error GoTo/Resume Next path.
- No Err object implementation change was needed: errObject.ReadMember already exposes HelpFile and HelpContext, and recordRuntimeError already copies validated HostError metadata.
- This closes the previously identified coverage gap without duplicating or changing the existing Err state implementation.
- Next: add a real external dispatch test for HRESULT-only host errors and confirm the HRESULT mapping reaches Err.Number.
- Execution remains unverified while Actions jobs fail before runner allocation.

---
