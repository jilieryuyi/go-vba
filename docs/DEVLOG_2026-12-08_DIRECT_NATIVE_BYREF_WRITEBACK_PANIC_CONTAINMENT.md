# 2026-12-08 — Contain panics from direct native ByRef writeback callbacks

## Finding

The native ByRef adapter exposed `SetWriteback` as a public callback hook. The dispatch-parameter builder normally installed a guarded `DispatchReference.Write` closure, but callers could use `SetWriteback` directly.

Both native synchronization entry points (`NativeAutomationByRefArgument.Sync` and `NativeAutomationDispatchParameters.SyncByReferences`) invoked that callback directly. A custom callback panic could therefore escape the native ByRef synchronization boundary.

## Change

- Added `writeNativeAutomationByRefCallback`, which converts callback panics into `DispatchReferenceCallbackPanicError` with operation `NativeAutomationByRef.Writeback`.
- Applied it to every direct native ByRef writeback invocation, including both single-argument and coordinated batch synchronization.
- Added Windows/amd64 regressions for both entry points using callbacks installed directly through `SetWriteback`.

The existing dispatch-builder callback remains guarded; the helper is an additional boundary for the public callback API and safely passes through errors already returned by guarded adapters.

## Verification

- Single-argument guard: `be1590c5`.
- Batch coordinator guard: `af87449f`.
- Regression tests: `fd6a933b`.
- Follow-up audit covering every writeback call site: `9920102d`.

Windows execution is pending. No passing test or CI claim is made.
