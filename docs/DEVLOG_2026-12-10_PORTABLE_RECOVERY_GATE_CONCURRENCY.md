# Portable recovery gate concurrent creation regression

Date: 2026-12-10

## Change

Added `TestRecoveryGatePortableConcurrentFirstOpenSharesCreatedFile` for the non-Unix-specialized recovery-gate opener.

The regression releases 32 goroutines against the same initially absent gate path. Every opener must succeed, every descriptor must identify the same regular file, and the resulting path must remain a regular file. This exercises the `Lstat`-then-`O_CREATE|O_EXCL` first-creation race and the retry path used by losing creators.

## Scope

This is an in-process concurrent-open regression. It does not prove cross-process locking correctness, hostile directory replacement resistance, or platform-specific filesystem durability. Those remain separate concerns.

## Validation

The test and source are committed, but no local Go toolchain execution was available in this session. GitHub Actions has recently failed before exposing job steps/logs; do not claim the test passed until a runner produces actionable output.

## Follow-up review

A follow-up build-constraint audit found that the earlier portable symlink test used `!linux`, while the corresponding implementation intentionally excludes Linux, Darwin, and the BSD family. The test constraint has been aligned with the implementation so unsupported platform combinations do not compile a test against a missing helper.

## Additional file-type coverage

The portable opener regression suite also verifies that an existing directory is rejected without replacing it, and that an existing regular gate file is opened through a descriptor that still identifies the same filesystem object.

## CI follow-up

A subsequent push workflow run (run ID `48584349585`) completed with failures in both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)`. The GitHub Actions API returned no step summaries for either failed job, and the run exposed no downloadable diagnostic artifacts. The failure cause is therefore unknown; it must not be attributed to the portable-gate tests without logs.

Before expanding recovery transaction behavior, restore an actionable CI baseline:
1. Obtain runner logs or a successful rerun with step-level output.
2. Separate formatting, compile, unit-test, race-detector, vet, and Windows Automation outcomes.
3. Fix the first reproducible failure, then rerun the full matrix.
4. Only after the baseline is green, add cross-process lease and crash-recovery changes.

No test pass is claimed by this entry.
