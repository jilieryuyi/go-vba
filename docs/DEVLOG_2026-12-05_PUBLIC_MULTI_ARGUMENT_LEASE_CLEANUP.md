# 2026-12-05 — Public multi-argument Host Lease cleanup

## Change

- Added `host_argument_public_adapter_lease_cleanup_test.go` in the external `govba_test` package.
- Invokes a real public Session procedure with two Host-owned ByRef arguments. The first location successfully acquires a Lease; the second location fails acquisition.
- The first Lease release also returns an injected error. The test verifies both the acquisition error and cleanup error remain discoverable through `errors.Is`, and that `errors.As` exposes `HostArgumentLeaseAcquireError` with its cleanup cause.
- Verifies deterministic acquisition order, release of the earlier Lease, zero remaining held leases, no Host writes, and unchanged Host values.

## Scope

This promotes an interpreter-internal cleanup guarantee to the stable public Host Adapter integration boundary. It does not change runtime behavior or claim that a multi-location Lease set is a global transaction.

## Validation

- Test commit: `7b03736fb98ea4001814ae3fa179354898de2238`.
- Go 1.23 execution remains pending; current Actions jobs have repeatedly failed without allocated runners or step logs. No test pass is claimed.
