# 2026-12-07 — Incremental WAL current-state index

## Changes

The WAL now maintains an in-memory projection keyed by domain identity and operation ID. The projection is updated when:
- a v1 snapshot is loaded;
- a new WAL frame is replayed after the snapshot boundary;
- an event is successfully appended and synced.

`CurrentRecords()` now refreshes under the shared path lock and returns a deterministic domain/operation-sorted copy of this projection. It no longer rebuilds the compact projection by scanning and reducing the entire in-memory history on every Registry refresh.

The full ordered `entries` history remains available and continues to be validated before a new append. This is an indexing optimization, not yet on-disk compaction.

Also fixed a duplicate snapshot-version constant declaration and reject a WAL that contains additional frames after exhausting the uint64 sequence space.

## Tests

Added deterministic-order coverage for CurrentRecords. Existing current-state projection tests continue to cover latest-record selection.

## Compatibility and scope

Snapshot v1 remains the only format wired into Open/Checkpoint. Snapshot v2 codec and digest helpers remain groundwork only. The in-memory projection reduces repeated Registry index reconstruction cost, but does not reduce WAL history memory or disk usage.

## Validation

Latest GitHub Actions jobs are reported as failed without step records (`steps: null`), so the runner provides no actionable Go compiler/test output. No test, race, vet, or formatting pass is claimed.
