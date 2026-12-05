# 2026-12-05 — Public Host Lease ordering through write-back

## Change

- Extended `host_argument_public_adapter_lease_cleanup_test.go` with an external-package public Session success-path test for two distinct Host ByRef locations.
- The test supplies references in reverse identity order and verifies Lease acquisition is stable by identity, while argument reads and writes preserve parameter order.
- Each Host `Write` rejects execution unless its own Lease is still held, proving the lock covers write-back rather than only the VBA execution window.
- Verifies reverse-order release, exactly one write per location, final values, and zero remaining held leases.

## Validation

- Test commit: `c386435fb163cc7481fad852e9af1a77d2525e7d`.
- Go 1.23 execution remains pending because recent Actions runs report failure with no job steps/log payload. No test pass is claimed.
