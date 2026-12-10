# Recovery Gate symlink rejection regression

Date: 2026-12-11

## Unix gate opener audit

The Unix implementation in `host_argument_transaction_mutation_batch_recovery_gate_open_unix.go` opens the gate with `O_NOFOLLOW`, `O_CLOEXEC`, and `O_NONBLOCK`, then calls `Fstat` and requires a regular file. This is a meaningful defense against a pre-existing symlink at the gate path: the process will not follow it and lock an unrelated target.

## Regression test

Added Unix-only `TestRecoveryLeaseGateRejectsSymlinkWithoutTouchingTarget`. The test installs a symlink at the operation gate path, attempts Acquire, expects failure, and verifies both the external target contents and the symlink directory entry remain unchanged.

Commit: `e33b4198e225da8d608e4b8b84f9dd865cd8908f`.

## Limits

This test covers a symlink already present before gate open. It does not prove safety against a concurrent root-directory replacement or unlink/recreate of a gate inode between operations. The in-process registry is keyed by pathname, while the cross-process lock is attached to an opened file object; those identities can diverge if an attacker can replace the gate entry. Avoid claiming race-free path handling.

## Validation

Pending. No Unix test, Windows test, race, or cross-platform success is claimed.

## Next

Inspect the Windows gate opener for reparse-point handling and add an equivalent Windows test. Then design a persistent gate identity/integrity strategy for gate unlink/recreate and root replacement races.