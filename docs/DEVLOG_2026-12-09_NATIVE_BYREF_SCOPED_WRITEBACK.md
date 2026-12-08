# Native ByRef scoped write-back integration

Date: 2026-12-09

Connected the Windows native DISPPARAMS ByRef write-back callback to the optional DispatchReference write-lease path.

Before this change, the native adapter's callback called DispatchReference.Write directly. It now calls writeDispatchReferenceScoped, so references implementing DispatchReferenceWriteLeaseProvider acquire a short-lived lease around the actual caller-storage write. Legacy references retain the previous behavior through the helper fallback.

Added a Windows/amd64 native DISPPARAMS regression test that mutates a native ByRef VARIANT cell, runs SyncByReferences, and verifies the adapter invokes Begin, WriteDispatchReference, and Close exactly once and publishes the value to caller storage.

Scope:
- This is a per-reference write lease, not a multi-argument transaction.
- The lease must serialize against invalidation for its lifetime and Close must release its lock/resource.
- COM interface pointer ownership and apartment affinity remain separate concerns.
- The Windows-specific test is committed but has not been executed in this environment because GitHub Actions failed before allocating runners.

Commits: integration `d32e8d0eb8c37535738f2b38b6bfd311079d8c89`; Windows regression test `16403d39d018c409144b2e5f9e768a033d4d300e`.
