# 2026-12-08 — Preserve non-error panic payloads during Automation clone rollback

## Problem

CloneOwnedAutomationValue recovered non-error panic payloads by formatting them with %v. That retained a readable message but discarded the original payload type and value, preventing callers from inspecting structured provider diagnostics. The loss was especially problematic when earlier COM references also needed rollback and retry.

## Change

- Added AutomationPanicError, which stores the original recovered value in Value.
- Its Unwrap method exposes error-valued panic payloads, preserving errors.Is and errors.As behavior.
- Updated the clone panic boundary to return the typed error without stringifying non-error payloads.
- Added a regression combining a structured non-error clone panic with a rollback Release panic. The test checks payload identity, cleanup classification, retry, and idempotence.

## Validation

No local Go toolchain execution is claimed. The change must be validated with focused runtime tests, the full Go suite, race detector, vet, and Windows native Automation tests on runners that execute actual steps.
