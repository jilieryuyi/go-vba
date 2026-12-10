# Combined transaction durability diagnostics

Date: 2026-12-11

## Change

Added `HostArgumentTransactionDurabilityCapabilities` and `InspectHostArgumentTransactionDurability`.

The snapshot reports receipt-journal and recovery-lease configuration independently and embeds each store's existing structured capability report. It performs no filesystem I/O and does not probe or upgrade guarantees. Nil and unopened stores are explicitly marked unconfigured and retain zero-valued capabilities.

This gives Host Adapter integrations one stable read-only entry point while preserving the source-specific store APIs.

## Commits

- Diagnostic snapshot: `89d0ebf041701d85c3792a4daf2cd2e8a31f4b76`
- Tests: `9ee1a32b650b3ca271d478571542016f3640e0f8`

## Validation

Not run in this session. No gofmt, compile, unit, race, vet, or cross-platform pass is claimed.

## Next

Wire the snapshot into adapter diagnostics only where a diagnostic surface already exists; avoid changing transaction semantics or introducing filesystem probes into hot paths. Then add platform-specific tests and validate the Windows durability fallback.
