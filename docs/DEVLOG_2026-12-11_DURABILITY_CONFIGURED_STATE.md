# Durability diagnostics: configured state versus backing-path availability

Date: 2026-12-11

## Change

Added `TestDurabilityInspectionKeepsConfiguredCapabilitiesAfterBackingRootsDisappear` to `host_argument_transaction_durability_test.go`.

The regression opens the file-backed Receipt Journal, Recovery Lease, immutable Manifest, and Host Commit Evidence stores, captures the combined diagnostics snapshot, removes all four backing directories, and captures the snapshot again.

It asserts that:
- all four stores remain reported as configured because their configured root identities remain present in the store objects;
- implementation-capability values remain unchanged;
- the diagnostics API does not perform filesystem I/O or silently reinterpret a configured store as unconfigured after external storage loss.

This makes an important API boundary explicit: `Configured` and capability fields describe construction/configuration and implementation behavior. They do not report current path availability or prove that the next store operation can succeed. Runtime availability remains observable through the actual store operation and its returned filesystem error.

The WAL is different: it owns an open file handle and has explicit Open/Closed/Poisoned lifecycle state. The existing WAL lifecycle diagnostics continue to report that state independently.

## Commit

- `519dbc0ee58e0f3110afdbfc159f1fdb5e134d45` — durability diagnostics configured-state regression.

## Validation

Not run in this session. No gofmt, compile, unit, race, vet, or cross-platform pass is claimed. Recent Actions failures with `runner_id=0` and empty steps remain infrastructure evidence only, not source-level test results.

## Next

- Add explicit build-tagged assertions for directory-sync capability reporting on Unix and !unix builds.
- Keep the capability snapshot read-only; do not add filesystem probes that would make diagnostics mutate or block on storage.
- Revisit a richer availability probe only as a separate opt-in API with explicit I/O semantics.
