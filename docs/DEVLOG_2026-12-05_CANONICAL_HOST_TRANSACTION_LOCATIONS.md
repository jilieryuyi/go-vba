# 2026-12-05 — Canonical Host transaction locations

## Implemented

- Single-reference transaction descriptor validation now reconstructs its location through `NewHostArgumentLocation` before returning it.
- This prevents custom descriptor implementations from bypassing the constructor with a zero-value location or whitespace-only identity.
- Location identity trimming is now guaranteed at the descriptor boundary, so batch deduplication and coordinator Begin receive canonical identities.
- Added a regression test for a zero-value HostArgumentLocation returned by a descriptor.
- Updated the public Host transaction API documentation.

## Verification boundary

Changes are committed on `main`. GitHub Actions jobs for the preceding batch have been failing before useful runner steps/logs are available. The current source has not been locally compiled or tested in this environment; do not interpret queued/failed workflow metadata as a passing test result.

## Architecture status

The public transaction descriptor and batch preflight APIs are still adapter-side utilities. They are not wired into `Session.InvokePublicProcedureWithHostArguments`. Existing Lease/versioned/compensation write-back remains the active execution path. Atomic multi-location Host transaction support must not be advertised as integrated.

## Next

- Inspect and refactor the internal Host write-back plan into explicit prepare/apply/rollback phases.
- Define an internal bridge that can carry validated public transaction descriptors without leaking public API types into internal runtime packages.
- Integrate the coordinator transaction only after all ByRef locations have been discovered and validated, and before the first Host read.
- Preserve existing behavior by default and add opt-in strict atomicity until end-to-end conformance tests pass.
