# 2026-12-05 — DispatchArgument ByRef binding

## Purpose

Connect the existing runtime `DispatchArgument.Reference` abstraction to the portable Automation reference-cell model. This is a platform-neutral bridge; it does not allocate native COM memory or invoke IDispatch.

## Implemented

- `BindAutomationDispatchReferences` accepts the DISPPARAMS-ordered argument slice and a parallel base-VARTYPE slice.
- Every ByRef argument must carry a non-nil `DispatchReference`.
- Alias identity uses `DispatchReferenceIdentity` when available. Otherwise, the comparable reference object itself is the call-scoped key.
- Aliased argument slots share one `AutomationDispatchReferenceBinding`, one `AutomationReferenceCell`, and one VT_BYREF descriptor. The first alias is sampled once and serves as the writeback proxy.
- Incompatible base VARTYPE contracts within one alias group are rejected.
- `WriteBack` writes each unique location once after successful Invoke. For legacy immediate-write references, a later failure triggers best-effort reverse-order compensation.
- `Discard` closes the set without touching caller storage and is intended for failed Invoke paths.
- Identity callback panics are converted to ordinary errors.

## Tests added

- Alias grouping, single read, shared cell and single writeback.
- Declared VARTYPE mismatch and missing reference rejection.
- Discard does not write back.
- Best-effort compensation after a later reference rejects writeback.
- Conflicting VARTYPE contracts for aliases.
- Identity callback panic containment.

## Important boundary

The fallback writeback path is not an atomic multi-location transaction. The existing HostArgumentTransaction protocol remains the correct mechanism when the Host adapter requires atomic commit across locations. This bridge also does not pin borrowed native pointers, allocate VARIANTARG/SAFEARRAY/BSTR memory, call IDispatch::Invoke, or release COM resources.

## Validation

No compile/test success is claimed. The current execution environment cannot resolve github.com for a local checkout, and the latest Actions jobs have not supplied usable step logs.

## Next

Implement the Windows-specific marshaller that consumes `AutomationInvokeCall` and `AutomationDispatchReferenceSet`, owns native argument buffers for the complete Invoke lifetime, and guarantees cleanup on all success/error/panic paths.
