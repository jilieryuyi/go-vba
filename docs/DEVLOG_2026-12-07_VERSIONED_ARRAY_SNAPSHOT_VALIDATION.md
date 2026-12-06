# 2026-12-07 — Versioned Host array snapshot consistency

## Problem

The public versioned-array adapter validated the declaration metadata's shape but did not validate that the array value returned alongside it actually matched that metadata. A Host implementation could therefore return a single "atomic" tuple whose bounds, rank, element subtype/default, or declaration identity disagreed. That invalid tuple could cross the public API boundary and fail later during interpreter staging, after more of the invocation path had been entered.

## Implementation

- Both versioned public adapter implementations now call `ArrayArgumentMetadata.ValidateValue` on the value and metadata returned by the same snapshot callback.
- A mismatch is wrapped with context and rejected before the interpreter receives the snapshot.
- Added public-surface adapter tests for a valid snapshot, bounds mismatch, element subtype mismatch, and a non-array value.
- Documented that the value, metadata, and version token must describe one storage version and that mismatched snapshots fail before VBA execution.

## Validation status

- Source inspection confirms both adapter snapshot methods perform the value/metadata consistency check.
- Regression cases are committed.
- GitHub Actions run for the test commit terminated before runner allocation: both jobs have no steps. No Go test result is available; do not treat the workflow conclusion as a code-test failure or success.
- No local Go test execution was available in this environment.
