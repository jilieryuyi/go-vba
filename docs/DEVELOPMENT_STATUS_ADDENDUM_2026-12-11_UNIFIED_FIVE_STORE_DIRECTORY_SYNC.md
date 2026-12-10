# Development status addendum — unified five-store directory-sync diagnostics

Date: 2026-12-11

## Implemented

All five file-backed persistence components now expose the same explicit directory-sync capability mode:

1. Registry WAL
2. Mutation receipt journal
3. Mutation-batch recovery lease
4. Immutable mutation-batch manifest
5. Host commit evidence

Each durability report retains the existing `DirectoryEntrySync` boolean and adds `DirectorySyncMode` (`supported` or `unsupported`). The new aggregate test opens all five stores and verifies that the boolean and mode agree with the platform implementation.

This is a consistency/diagnostics improvement only. It does not convert the non-Unix best-effort implementation into a durable directory flush, and it does not assert hardware-level durability.

## Commits

- `652e57b` — manifest mode.
- `0a825b5` — commit-evidence mode.
- `9739a6f` — immutable-store consistency assertions.
- `d9acaad` — cross-check all five stores in one test.

## CI

GitHub Actions run `48607303991` for `d9acaad` completed with failure in both jobs. The GitHub jobs response did not include runner names, start times, or steps, consistent with the earlier runner-allocation failure pattern. No test execution or pass is claimed.

## Next engineering step

The capability-reporting surface is now consistent. Move back to behavioral verification: inject a directory-sync failure after a successful no-replace publication, reopen from a fresh store instance, verify the published immutable record is recognized exactly once, and prove that retry cannot create a second logical version or re-execute the Host mutation.
