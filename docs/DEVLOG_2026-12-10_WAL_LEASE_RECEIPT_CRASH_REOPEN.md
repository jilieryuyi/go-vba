# WAL + recovery lease + mutation receipt crash/reopen regression

Date: 2026-12-10

## Test added

`host_argument_transaction_crash_reopen_wal_receipt_test.go` adds:

- `TestWALLeaseReceiptCrashReopenPreservesPreparedRecoveryBoundary`

The test launches the current test binary as a child process. The child:

1. Opens the WAL-backed operation registry and reserves an operation.
2. Persists the irreversible CommitDecided state.
3. Acquires the file-backed recovery lease (epoch 1).
4. Persists epoch 1 to the operation WAL.
5. Writes an Applying mutation receipt at epoch 1 through the real epoch-guarded file receipt store.
6. Closes the WAL, deliberately exits with code 73, and does not release the recovery lease.

The parent then reopens the WAL and receipt store, verifies CommitDecided(epoch 1) and Applying(epoch 1), and confirms that lease acquisition fails closed while the crash-left marker remains. After the harness explicitly confirms child termination, it removes the stale marker, acquires epoch 2, advances the WAL high-water mark, and rebinds the still-Applying receipt to epoch 2.

The test then models the ambiguous window in which the Host accepted the conditional mutation but the worker died before writing Applied. A successor at epoch 2 reopens the Applying receipt, performs exactly one authoritative Host observation, sees ExpectedAfter, and advances the receipt to Applied without invoking Apply again. This is the critical no-blind-replay recovery behavior.

## Safety boundary

This test covers a real process boundary and durable reopen across WAL, lease, epoch, and receipt components. It does not simulate power loss at each filesystem syscall, nor prove atomicity between an Office Host side effect and the local receipt journal. The Host-after-state is modeled by the parent test adapter; the subprocess boundary is real for WAL, lease, and receipt persistence.

Exactly-once external Host effects still require atomic Host-side fencing/idempotency or an authoritative Host-side receipt protocol.

## Validation

No local Go execution is available in this session. GitHub Actions status must be checked after the commit; runner-allocation failures are not test passes.
