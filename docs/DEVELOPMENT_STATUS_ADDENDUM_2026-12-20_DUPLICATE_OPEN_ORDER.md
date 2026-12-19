# Development status — Duplicate Open file-number ordering (2026-12-20)

- Added `TestOpenDuplicateFileNumberFailsBeforeProviderSideEffects` to the consolidated file-I/O test file.
- Opens one file at file number 130, then attempts a second path at the same number.
- Asserts `ErrFileAlreadyOpen`, no provider stream for the second path, unchanged original handle, and original stream remains open and closable.
- This verifies direct OpenFileNumber resource-ordering behavior. Source-level VBA statement evaluation precedence remains an explicit follow-up.
- Test commit: `d604e07ab4fc27ab254065f00224c107ec76b60e`.
- CI execution is still pending; current recent workflow runs have remained queued.
