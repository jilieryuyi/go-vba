## 2026-12-05 — HostError metadata through VBA error handler

- Added TestExternalHostErrorMetadataFlowsThroughVBAHandler using a host adapter that returns runtime.NewHostError(440, description, source, helpFile, helpContext, cause).
- A parsed VBA procedure handles the external failure with `On Error GoTo Handler`, reads Err.Number, Err.Description, and Err.Source, then resumes the continuation.
- The regression checks that explicit host error number 440 and its description/source survive the interpreter mapping, and that the caller continues to execute.
- This establishes a concrete adapter contract for Office-kernel integrations: return runtime.HostError when the host has authoritative VBA error metadata.
- Test execution remains unverified because Actions jobs fail before runner allocation (`steps=null`).
- Next: propagate HelpFile/HelpContext through the Err object and cover HRESULT-only host failures.

---
