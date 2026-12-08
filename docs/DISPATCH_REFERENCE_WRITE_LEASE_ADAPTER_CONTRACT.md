# DispatchReference write-lease adapter contract

Date: 2026-12-09

## Purpose

The optional `DispatchReferenceWriteLeaseProvider` capability serializes one caller-storage publication with invalidation of that same reference. It is deliberately narrower than an Automation invocation transaction: it does not make a group of ByRef arguments atomic and it does not manage COM object ownership.

The Windows `BuildNativeAutomationDispatchParameters` path now routes native DISPPARAMS write-back through `writeDispatchReferenceScoped`. A concrete caller-storage reference may therefore opt into the lease without changing the native IDispatch pointer wrapper.

## Boundary findings

- The native IDispatch wrapper owns a COM interface pointer and is responsible for AddRef/Release and apartment rules. Its lifetime is not the lifetime of a caller's ByRef storage location.
- The DISPPARAMS ByRef callback is the caller-storage boundary. Lease acquisition belongs around the callback that actually publishes the decoded value.
- Existing callback-backed test references implement Read/Write and identity only. They prove the fallback path, not a production lock or COM-apartment implementation.
- No concrete production caller-storage reference has yet been established as safe to lease. Do not add the capability to a type merely because it wraps an IDispatch pointer.

## Required adapter semantics

A reference may implement `DispatchReferenceWriteLeaseProvider` only when it can guarantee all of the following:

1. **Atomic acquisition versus invalidation.** Begin either fails without granting write access, or returns a lease that prevents the target storage from expiring, being rebound, or being concurrently invalidated until Close completes.
2. **Single-location scope.** The lease protects the exact storage identity represented by that DispatchReference. It does not imply atomicity across aliases or multiple arguments.
3. **Write through the leased capability.** The lease's Write method publishes to the same storage protected at acquisition; it must not re-resolve a mutable handle to a different target. If the reference also exposes an optimistic revision, the lease must expose that revision while held so the runtime can compare the captured revision after acquisition and before Write.
4. **Deterministic release.** Close releases the lock/pin even when Write fails. Close must be idempotent or otherwise have a clearly documented single-call contract.
5. **Apartment affinity.** For COM-backed storage, acquisition, write, and release must obey the owning apartment's rules. A mutex alone does not make a cross-apartment COM call valid.
6. **Locked revision.** If the reference implements `DispatchReferenceVersion`, its lease must implement `DispatchReferenceWriteLeaseVersion`; the runtime compares the captured revision while the lease is held and refuses publication on mismatch. This closes the gap between unlocked preflight and lease acquisition.
7. **Ownership separation.** The lease does not AddRef/Release unrelated VARIANT payloads or transfer ownership of the native IDispatch wrapper.
8. **Failure reporting.** A failed acquisition means no write was attempted. A Write or Close failure may follow a partial write; the runtime treats that outcome as attempted and may compensate using the same scoped capability.

## Required conformance tests

A concrete adapter should test:

- concurrent invalidation blocks until lease Close, or Begin fails before Write;
- a handle rebound while acquisition races cannot redirect the leased write;
- Write error and panic still lead to Close;
- Close error and panic are surfaced without losing the caller-storage cleanup obligation;
- COM-backed implementations execute on the correct apartment;
- a later ByRef destination failure triggers compensation only for writes actually attempted;
- two distinct references remain independently leased; no claim of multi-reference atomicity is made.

## Compatibility

Adapters that do not implement the optional provider continue through lifecycle validation followed by the legacy Write callback. This is a compatibility fallback, not a race-free guarantee against concurrent invalidation. Adapters requiring all-or-nothing publication across multiple ByRef values must use the existing outer Host transaction capability.

## Current implementation status

The runtime helper, Windows native DISPPARAMS integration, and lease success/failure-path tests are committed. The current Windows integration test uses a purpose-built fixture; it does not prove a production caller-storage implementation. The next implementation task is to identify each concrete caller-storage reference type and either add a truthful lease implementation with native conformance tests or document why it must remain on the legacy path.
