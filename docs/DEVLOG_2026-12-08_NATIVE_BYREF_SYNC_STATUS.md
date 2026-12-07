# 2026-12-08 — Native ByRef synchronization status

## Change

`NativeAutomationDispatchParameters` now exposes `ByRefStatus()` so callers can inspect synchronization independently of the `IDispatch::Invoke` error return. The status distinguishes:

- `pending`: native ByRef outputs have not yet been synchronized
- `complete`: runtime cells and caller storage have been synchronized
- `retry_pending`: synchronization encountered a retryable callback/publication error
- `cleanup_pending`: transaction cleanup remains outstanding
- `failed`: a terminal ByRef transaction error was recorded

The status includes pending argument count, retryability, cleanup-pending state, and the last synchronization error. `SyncByReferences` records its latest result, so a successful retry clears the previous error and moves the status to `complete`.

This deliberately does not claim that `Invoke` itself succeeded. Invoke HRESULT and ByRef synchronization are separate dimensions: a COM server may return a failing HRESULT while also having modified `[in,out]` arguments, and the existing invocation policy still synchronizes those outputs before returning the HRESULT error.

## Tests

- `TestNativeAutomationByRefSyncStatusTracksRetryableCallerWriteback` checks the pending state, a transient caller-storage writeback failure, and successful retry without re-publishing the internal cell value.

## Validation

Changes were committed to `main`. Windows-only tests could not be executed in this session, and no CI success is claimed.
