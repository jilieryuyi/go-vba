# 2026-12-08 — Retryable Automation value close failures

## Problem

`CloseOwnedAutomationValue` previously walked the Automation value recursively and called provider `Close` methods directly. A returned Release error was returned to the caller without retaining the callback for retry. A provider panic could also interrupt array traversal, preventing later owned references from being released.

This differed from the explicit Automation owner and clone rollback paths, which already use `AutomationResourceScope` to preserve failed cleanup obligations.

## Change

- Route direct Automation value teardown through `automationValueCleanupScope`.
- Let the resource scope execute every Release callback and retain callbacks that return errors or panic.
- Return `AutomationCloseError` when cleanup remains pending. It unwraps the original cleanup error and exposes `RetryCleanup`.
- Keep successfully released leaves discharged; retry touches only outstanding cleanup callbacks.
- Preserve the existing rule that ordinary Host objects and `VT_BYREF` targets are borrowed and are not released by this operation.

## Regression coverage

- `TestCloseOwnedAutomationValueRetainsReleaseErrorForRetry`: a failed Release is retained, retried, and not repeated after success.
- `TestCloseOwnedAutomationValueContinuesAfterReleasePanicAndRetries`: a Release panic does not prevent sibling cleanup; the panic cause remains discoverable and the failed callback is retryable.

## Verification

Production commits: `e7e4d3fbaf5b780d369e67e99b1a4840381a098e` (scope-based teardown) and `7d3c7ba93467ceffd4e2ba6817054f77827da42b` (remove superseded direct-release walker).

Test commit: `b02bd65414be96d453922fc8a78d906ed5f2b6af`.

No local Go command was run. Compilation, focused tests, race tests, vet, and Windows Automation behavior remain unverified. Do not treat the commits as passing test evidence.

## Follow-up audit — cyclic payload safety

- Replaced recursive `automationValueCleanupScope` traversal with an iterative depth-independent walk.
- Track slice backing-view identity (`pointer`, `length`, `capacity`) to stop self-referential or cyclic `[]AutomationValue` payloads from causing unbounded recursion or duplicate traversal.
- Preserve left-to-right resource registration, so the scope still releases in reverse acquisition order.
- Added `TestCloseOwnedAutomationValueHandlesCyclicArrayPayload`, which deliberately supplies a malformed self-referential nested Variant and verifies the owned COM wrapper is released exactly once. This teardown path intentionally remains defensive and does not require `Validate` to succeed first.
- Production commit: `486d508c4183355bc909dd18c9cfe5233fda0a9b`; regression commit: `588435e676f157aab75c8536d4b4e2b77947fe67`.

