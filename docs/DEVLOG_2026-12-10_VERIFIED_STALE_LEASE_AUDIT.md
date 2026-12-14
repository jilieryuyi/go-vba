# Verified stale-lease cleanup audit trail

Date: 2026-12-10

This increment hardens crash-left recovery lease cleanup.

Previously, the cleanup API required a non-empty caller-supplied verification string, checked the lease marker identity when the marker was parseable, then removed the marker. The verification rationale was not persisted, so the destructive administrative action left no durable local audit artifact.

The cleanup path now writes a separate, create-exclusive JSON audit record before removing the stale marker. The record binds:
- operation domain, operation ID, and fingerprint;
- SHA-256 digest of the exact lease marker bytes (the ownership token itself is not copied into the audit);
- the caller-supplied verification rationale;
- UTC recording time and audit schema version.

The audit file is synced, then the containing directory is synced, before the lease marker is removed. The marker removal is followed by another directory sync. If audit publication fails, cleanup fails closed and leaves the lease marker in place.

The crash-cleanup regression test now verifies that exactly one audit record is present and that it binds the intended operation, marker digest, and verification rationale. A separate test assertion typo was also corrected: the first acquired lease is now checked directly for epoch 1.

This is an operational audit improvement, not proof of tamper-evident or centralized audit storage. The audit record remains local filesystem evidence and inherits the filesystem durability/security properties.
