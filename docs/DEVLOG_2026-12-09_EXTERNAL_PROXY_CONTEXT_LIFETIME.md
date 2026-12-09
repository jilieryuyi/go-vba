# External proxy context lifetime — 2026-12-09

## Finding

Clearing the proxy revision registry on successful Close released the registry's identity keys, but an already-issued proxy cell still retained its Host read/write closures. The variable abstraction had no owning-context guard, so a stale l-value could continue invoking Host callbacks after its EvaluationContext was closed. A later proxy construction could also attempt to repopulate the revision registry unless the registry accessor rejected closed contexts.

## Runtime changes

- Added an owning EvaluationContext pointer to proxy variables.
- attachProxyRevision binds every proxy cell to its context, including cells with absent or non-comparable identities.
- variable.currentValue, assignValue, and currentDispatchRevision reject access when the owning context is no longer open.
- sharedProxyRevision and attachProxyRevision refuse to create shared revision state once the context is closed or sealed for teardown.
- The guard uses EvaluationContext.ensureOpen, preserving the existing teardown-depth allowance for legitimate cleanup callbacks.

## Regression coverage

- Existing successful Close registry cleanup and failed Close retry retention tests remain.
- Added stale proxy read/write rejection after Close.
- Added stale dispatch-revision rejection after Close.
- Added protection against recreating the proxy revision registry through late proxy attachment.

## Commits

- dd08ae3bf7082fd7011310c1bb4eea31b2b158c1 — add proxy context guard to reads and writes.
- 87e4ec539394f87a901a251a5d03c3e5fb446064 — bind proxies to their context and guard revision registry access.
- 98c0be6428d25fcf2521aac115cd7ab5344998ec — reject stale revision reads.
- 865ae73588a3540c784ee0e383bad40fa0b53a9b — extend lifecycle regression tests.
- a5d25e03473220a9e97e5473f0f562bf94c30e4e — clarify lifecycle documentation.

## Verification

GitHub Actions created push run 48192422330 (Go, run #17963). Its initial attempt reported failure in both the Go 1.23 test job and Windows native Automation job. The connector did not expose job logs (the log download endpoint returned BlobNotFound), so the failure cause could not be diagnosed from available evidence. Failed jobs were re-run, but the retry also reported failure in both jobs. The connector again returned no job logs (BlobNotFound). Do not treat this work as verified until the retry completes successfully.

## Next

Audit every proxy access path that can bypass variable.currentValue or assignValue, especially staged ByRef snapshots and dispatch snapshot readers. Then design reset-generation invalidation separately from whole-context Close so a Static reset cannot invalidate unrelated live proxies.
