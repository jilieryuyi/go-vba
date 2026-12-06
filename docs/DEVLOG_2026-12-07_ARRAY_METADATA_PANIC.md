# 2026-12-07 — Recover Host array metadata callback panics

## Problem

The public Host array adapter invoked `HostArrayArgumentReference.ArrayMetadata` directly. This callback is used during argument preflight, before the VBA procedure body runs. A Host implementation panic could therefore escape the public adapter boundary rather than returning through the normal invocation error path.

## Changes

- Added `readPublicHostArrayMetadata`, a single guarded callback boundary.
- Converted callback panics into `HostArgumentCapabilityPanicError` with capability `array metadata`.
- Preserved the original panic payload; error payloads remain discoverable through `errors.Is/As`.
- Added a regression test exercising the public array adapter and checking both error classification and cause preservation.
- Documented the callback behavior in `docs/HOST_ADAPTER.md`.

## Validation

- Static inspection confirms `publicHostArrayArgumentAdapter.ArrayMetadata` uses the guarded helper.
- Regression test is committed.
- No local Go test execution is available in this environment. Recent Actions jobs have no runner steps, so CI has not provided compilation/test evidence.
