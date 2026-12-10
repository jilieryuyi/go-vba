# Development status addendum — 2026-12-11 stale cleanup sync fault injection

## Change

Routed verified stale lease cleanup's post-unlink directory synchronization through the store's package-private injectable sync boundary. The default implementation remains `syncWALSnapshotDirectory`; production behavior is unchanged unless package tests install a fault injector.

Extended `TestRemoveVerifiedStaleRecoveryLeaseAcceptsStrictlyValidMarker` to inject a deterministic first directory-sync failure after the marker is unlinked. It verifies:

- the first cleanup reports the injected durability error;
- the marker is already absent;
- retry re-syncs the parent directory and succeeds;
- another idempotent cleanup re-confirms directory durability rather than assuming absence alone proves persistence.

Together with the Release fault-injection regression, this now exercises the same unlink/sync/retry boundary for both normal owner release and verified stale-owner cleanup.

## Commits

- `9f5f6687bf2d5ac82534c4cb3490deed235cdc22` — route stale cleanup through the injectable sync boundary.
- `885a844041425a210dea804e2f5f662163045bfc` — inject sync failure and verify stale cleanup retry.

## Validation

Committed to `main`. The latest GitHub Actions status must be checked for an actual runner execution; prior runs have repeatedly failed with runner allocation errors (runner_id 0, zero steps). No successful build or test is claimed.

## Next

Inspect the platform-specific implementation of directory synchronization and its documented guarantees. In particular, separate "unsupported directory sync" from genuine durability failure on Windows, without silently treating either as durable success.
