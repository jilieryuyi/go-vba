# Development status addendum — explicit directory-sync mode

Date: 2026-12-11

## Change

Added the public `HostArgumentTransactionDirectorySyncMode` diagnostic enum:

- `supported`: this build issues a real directory-sync operation. Runtime errors remain observable and are returned by the storage operation.
- `unsupported`: this build uses the portable best-effort fallback and does not claim directory-entry durability.

The WAL, receipt journal, and recovery lease durability capability snapshots now expose this mode alongside the existing boolean capability. This makes the platform limitation explicit in each store's diagnostic result and prevents a nil result from the non-Unix no-op fallback from being mistaken for proof of durable directory metadata.

No storage operation semantics were changed: unsupported platforms retain the documented best-effort behavior; platforms that issue directory sync continue to return genuine runtime sync failures. The mode is a build capability, not a claim that a particular filesystem or device honors flushes.

## Tests

Added `TestDirectorySyncModeIsExplicitAcrossDurableStores` to verify that all three store capability snapshots report a mode consistent with their existing support flag.

Added `TestUnsupportedDirectorySyncModeDoesNotImplyDurability` for non-Unix builds to make the no-op fallback and explicit unsupported mode observable together.

## Validation

GitHub Actions runs triggered by this change failed before assigning runners. The latest run had two jobs with no runner name and zero steps. No gofmt, compilation, unit-test, race, vet, or Windows-native test pass is claimed.

## Next

Obtain an executable CI runner and validate Linux/Unix and Windows builds. In particular, confirm that the Windows capability reports `unsupported`, while injected directory-sync errors on supported platforms remain distinguishable from that capability state.
