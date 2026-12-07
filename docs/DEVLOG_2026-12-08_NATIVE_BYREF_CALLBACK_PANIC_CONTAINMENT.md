# 2026-12-08 — Contain host callback panics in native ByRef dispatch

## Finding

The platform-neutral dispatch layer already wraps `DispatchReference.Read` and `Write` callbacks with `DispatchReferenceCallbackPanicError`. The Windows native DISPPARAMS builder bypassed those boundaries in its initial ByRef snapshot path, and installed the raw `Reference.Write` method as the post-Invoke callback.

A host-provided reference could therefore panic while preparing a native call or synchronizing a ByRef result, escaping the adapter's normal error and cleanup flow.

## Change

- Route native ByRef input reads through `readDispatchReference`.
- Route post-Invoke caller writeback through `writeDispatchReference`.
- Add Windows/amd64 regressions for panicking caller Read and Write callbacks. Both assert the typed panic error and operation name.

## Verification

Implementation: `2b9cd2ce`.
Windows regression tests: `7b5d0b3b`.

The Windows-specific tests have not been executed in this environment. The current GitHub Actions runner reports failed jobs without accessible step logs; no test, race, vet, or Windows matrix success is claimed.
