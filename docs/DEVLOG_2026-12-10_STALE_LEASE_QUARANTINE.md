# Stale recovery lease quarantine cleanup

Date: 2026-12-10

## Change

Stale lease cleanup no longer validates a pathname and later calls Remove on that pathname. It first atomically renames the active marker to a unique quarantine pathname in the same directory, then reads and compares the claimed bytes with the bytes previously validated.

If the claimed bytes differ, cleanup refuses removal and attempts a no-overwrite restore using a hard link. The restore cannot replace a marker created by a new owner while the old marker was quarantined. If the active path is already occupied or hard links are unavailable, the quarantine is retained and the error identifies it for manual recovery.

If the claimed bytes match, cleanup syncs the directory, writes the audit record, and only then removes the quarantined marker and syncs the directory again.

## Tests

- Verify restoration succeeds when the active path is vacant.
- Verify restoration refuses to overwrite a newly-created active marker and retains both the new marker and quarantined bytes.
- Existing verified stale cleanup coverage exercises the normal quarantine, audit, and removal path.

## Failure and portability boundaries

- A process crash after the rename but before audit/removal can leave a `.stale-lease-*.quarantine` file while the active marker path is vacant. This is intentionally fail-closed; automated quarantine reclamation is not implemented.
- If audit persistence fails, the marker remains quarantined rather than being silently restored or deleted. Operators must inspect the quarantine and audit directory before recovery.
- The restore path relies on same-filesystem hard-link support for no-overwrite semantics. If unsupported, it retains the quarantine and returns an error rather than using an unsafe replacing rename.
- This narrows the stale-cleanup pathname race; it does not turn the directory-backed lease store into a distributed lock service. Host fencing remains the authority against stale workers, and multi-host filesystem semantics depend on the backing filesystem.

No test, race, vet, or Windows execution result is claimed by this change.
