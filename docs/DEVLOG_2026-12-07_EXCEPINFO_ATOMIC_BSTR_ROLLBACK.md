# 2026-12-07 — Atomic EXCEPINFO BSTR allocation and rollback

## Implementation

The Windows/amd64 event sink now builds EXCEPINFO BSTR fields in local ownership first and transfers them to the native structure only after every requested allocation succeeds.

- Source, HelpFile, and Description allocations are staged.
- If any allocation fails, all earlier staged BSTRs are freed.
- EXCEPINFO is reset to a deterministic failure state; no partially transferred BSTR pointer remains visible.
- The exporter returns `E_OUTOFMEMORY` when a BSTR allocation fails, and the event Invoke callback propagates that HRESULT instead of replacing it with generic `E_FAIL`.
- Added injectable allocation/free seams and regression `TestNativeAutomationEventExceptionInfoRollsBackPartialBSTRAllocation`.

## Ownership

The event sink owns staged BSTRs before transfer. On successful transfer, the COM caller owns the EXCEPINFO BSTRs and must clear them. On failure, staged allocations are reclaimed by the sink and EXCEPINFO exposes no BSTR pointers.

## Verification

Windows/amd64-only. No Windows runner was available for this change, so compilation and runtime execution remain pending. Run:

```powershell
go test ./internal/runtime -run '^TestNativeAutomationEventExceptionInfo(RollsBackPartialBSTRAllocation|PreservesTypedMetadata|OwnsDescriptionBSTR)$'
go test ./...
go test -race ./...
go vet ./...
```

