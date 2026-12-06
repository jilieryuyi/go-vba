# 2026-12-07 — Snapshot v2 codec and prefix digest groundwork

## Changes

Added a compact snapshot v2 payload model containing:
- the latest validated record for each domain/operation pair;
- the global sequence high-watermark;
- the previous checkpoint sequence and digest;
- the digest of the current complete WAL prefix.

Added a SHA-256 hash chain over the exact WAL frame encoding (length header, JSON event payload, and CRC32 trailer). The chain can be advanced from a prior checkpoint digest over only the newly appended suffix. This provides a verifiable way to distinguish the expected pre-truncation WAL prefix from unrelated or modified records without storing every historical event in the compact snapshot.

Added helpers to:
- build a compact v2 payload from a validated full history and a trusted prior checkpoint boundary;
- validate baseline and digest metadata;
- encode/decode a version-2 snapshot envelope with CRC32 and strict single-JSON decoding.

Regression tests cover incremental-vs-full digest equivalence, invalid sequence gaps, malformed prior digests, compact baseline size, v2 payload validation, codec round trip, and checksum tampering.

## Important scope boundary

The existing on-disk Checkpoint/restore path is still snapshot v1 and still retains full history. The v2 model, digest chain, and codec are implemented as isolated primitives; they are not yet wired into Checkpoint, loadWALSnapshot, replayAndRepairTail, or the Registry adapter.

This separation is intentional: the next integration step must preserve the existing Entries/Registry semantics, including recovery after a crash between publishing the new snapshot and truncating the WAL. In particular, a compact baseline cannot simply replace the current full entries slice because existing callers reconstruct registry state from the ordered event history.

## Validation status

GitHub Actions jobs still do not provide runner step records, so no actual Go test, race, vet, or formatting result is available. The changes are committed but remain unverified by CI.

A further boundary invariant is enforced: when the previous checkpoint sequence equals the current baseline high-watermark, the previous and current prefix digests must be identical. A regression test rejects a payload that changes the digest without advancing the checkpoint.
