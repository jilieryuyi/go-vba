# 2026-12-07 — Recover versioned Host array snapshot panics

## Problem

The public versioned Host array adapter called the Host-provided atomic snapshot callback directly. A panic from that callback could escape the adapter boundary instead of participating in the normal error and lease-cleanup path.

## Changes

- Added one shared snapshot-call helper used by both public versioned-array adapter wrappers.
- Host callback panics are converted to `HostArgumentCapabilityPanicError` with capability `versioned array snapshot`.
- The original panic value is retained; if it is an error, callers can inspect it with `errors.Is/As`.
- Added a regression test asserting both typed panic classification and preservation of the original error cause.
- Documented the behavior in `docs/HOST_ADAPTER.md`.

## Scope

This change protects the pre-execution snapshot read. Compare-and-write remains under the interpreter's existing write-back panic handling because a panic there may occur after Host storage has already been modified and must not be mislabeled as a harmless capability-read failure.

## Validation

- Static source inspection confirms both versioned adapter variants use the shared protected snapshot helper.
- Regression test is committed.
- No local Go test result is available in this environment; GitHub Actions runner allocation has remained unavailable in recent runs.
