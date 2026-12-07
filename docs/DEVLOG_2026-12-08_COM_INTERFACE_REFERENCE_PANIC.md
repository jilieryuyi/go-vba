# 2026-12-08 — COM interface reference and IDispatch ABI panic containment

## Implementation

- Added a shared panic boundary to IUnknown::AddRef, Release, and QueryInterface.
- QueryInterface now handles the unusual but important case where a callback writes a non-NULL interface pointer and then panics: it attempts compensating Release. If Release fails, NativeAutomationQueryInterfaceError retains the cleanup scope for RetryCleanup.
- Failed-HRESULT and panic-path QueryInterface output cleanup now share one implementation.
- Wrapped native event sink IDispatch entrypoints: QueryInterface, AddRef, Release, GetTypeInfoCount, GetTypeInfo, and GetIDsOfNames. Unexpected Go panics map to failure HRESULTs (or zero reference counts) rather than crossing the native ABI.
- Event sink registry locks are released through deferred unlock on panic paths. Final Release removes the registry entry under lock and frees native allocations after leaving the critical section.
- Added tests for AddRef panic and QueryInterface partial-output cleanup, including a retry after compensating Release panics.

## Validation

Not executed. Latest Actions run 47872237828 reports runner_id=0 and zero steps for both Linux and Windows jobs. This is a runner allocation failure; it provides no evidence that tests passed or failed.
