# 2026-12-05 — Owned native IDispatch reference

## Implemented

Added a Windows/amd64 `NativeAutomationDispatchReference` wrapper for explicit COM interface lifetime management.

- `NewNativeAutomationDispatchReference` acquires an owned reference from a borrowed IDispatch pointer with IUnknown::AddRef.
- `AdoptNativeAutomationDispatchReference` takes ownership of an already-owned reference without incrementing it.
- `Invoke` serializes a synchronous Invoke against Close, preventing Release while the call is in progress.
- `Close` releases exactly one owned interface reference and is idempotent.
- `Register` lets an AutomationResourceScope own the reference and release it in reverse cleanup order.
- Null pointers, null vtables, null AddRef/Release entries, closed references, and nil receivers are rejected.

## Ownership and threading contract

The wrapper owns exactly one COM reference. A caller using the borrowed constructor must keep its own borrowed reference valid until AddRef has completed. A caller using the adopt constructor must not independently Release the transferred reference.

This wrapper does not initialize COM, choose an apartment, marshal interfaces across apartments/threads, or make an apartment-bound COM object thread-safe. Invoke is synchronous and serialized only against this wrapper's Close method. The application remains responsible for calling on a COM-compatible thread and for respecting the object's apartment affinity.

The raw Pointer accessor is diagnostic/interop-only; callers must not retain it across Close or use it for unsynchronized invocation.

## Tests

Added Windows/amd64 guard-path tests for NULL pointers, nil receivers, and invalid resource-scope registration. These tests do not substitute for a live COM integration test with a real IDispatch implementation.

## Validation

The implementation and tests are committed to `main`. GitHub Actions currently reports failed jobs but the available run/job API responses expose no step metadata or logs. No successful Windows build or test result is claimed.

## Next

1. Add native VT_BYREF storage cells with deterministic ownership and transactional writeback.
2. Add SAFEARRAY allocation/access/cleanup and multidimensional bound tests.
3. Add a real Windows COM integration fixture to validate AddRef/Release and Invoke behavior.
4. Connect the native wrapper to the interpreter's external-dispatch adapter while preserving DispatchReference aliasing and error semantics.
