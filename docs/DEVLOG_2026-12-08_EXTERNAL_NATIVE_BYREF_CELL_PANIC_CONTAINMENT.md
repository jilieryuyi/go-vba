# 2026-12-08 — Guard external Automation reference writes during native ByRef sync

## Finding

A final host-callback boundary remained in the Windows native ByRef synchronization coordinator. When a ByRef descriptor uses an external `AutomationReference` implementation (rather than the runtime's ordinary or owned cell types), `SyncByReferences` published the decoded value with a direct `reference.cell.Write` call.

That bypassed the existing `writeAutomationReference` panic boundary. A custom host reference could panic after the native Invoke and escape synchronization, despite the earlier protection around the outer dispatch-reference writeback callback.

## Change

- Route external-cell publication through `writeAutomationReference`.
- Add a Windows/amd64 regression using a custom external reference whose Write callback panics.
- Assert that synchronization returns `AutomationReferenceCallbackPanicError` with operation `AutomationReference.Write`.

This closes a distinct boundary from the caller-storage writeback protection in the preceding change: the former protects the runtime reference cell, the latter protects the caller's DispatchReference storage.

## Verification

Production fix: `aaadb0ee`.
Regression: `91b38afb`.

Windows-specific execution remains pending; no passing test or CI claim is made.
