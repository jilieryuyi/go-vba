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
