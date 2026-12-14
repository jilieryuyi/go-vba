# Operation-scoped recovery transition gate

Date: 2026-12-10

## Implementation

The file-backed recovery lease store now uses an operation-scoped gate directory (<lease-path>.gate) created with os.Mkdir. Directory creation is the cross-process acquisition primitive for cooperating processes on a filesystem that provides atomic directory creation.

The gate covers the complete state transition in Acquire, Release, and RemoveVerifiedStale: lease marker creation, fencing epoch allocation/publication, owner-byte validation, quarantine, audit, and removal.

Gate release and directory-sync failures are propagated. If Acquire cannot durably release its gate, it returns an error and does not return the acquired lease handle.

## Crash semantics

The gate is deliberately non-expiring. A process crash while holding it leaves the .gate directory behind. Subsequent Acquire, Release, and stale cleanup operations fail closed with the recovery-owned error. This avoids guessing whether an owner is merely paused or dead.

Recovery is an operator action:
1. Stop or fence every process that could use this operation.
2. Independently verify the gate owner cannot resume.
3. Inspect the gate directory and associated lease marker / epoch files.
4. Remove the exact .gate directory only after that verification, then sync the parent directory.
5. Retry the intended lease transition.

The gate directory intentionally has no expiring PID lease. Automatic stale-gate deletion would reintroduce unsafe liveness inference.

## Tests added

- A held gate rejects both Acquire and stale cleanup; after release, Acquire succeeds.
- A child process creates the gate and exits without releasing it. A parent process observes fail-closed behavior, performs explicit test-harness recovery after the child is confirmed exited, and then acquires successfully.

## Boundaries

This is an operation-scoped filesystem coordination primitive, not a general distributed lock service. Correctness depends on atomic directory creation, rename/link semantics, and directory durability guarantees of the backing filesystem. Network filesystems and multi-host deployments must validate those guarantees independently. Host-side fencing remains necessary to reject stale workers.

No Go test, race, vet, or Windows result is claimed until CI or a local toolchain executes the suite.

## Release retry semantics

Release serializes concurrent calls with an in-process mutex and does not permanently consume a transient gate-contention error. If another operation currently owns the gate, Release returns the recovery-owned error without changing its retryable state. Once the gate becomes available, the caller may invoke Release again. A regression test covers this sequence.
## Gate owner metadata

Each gate now contains an `owner.json` record with schema version, PID, hostname, random token, and UTC creation timestamp. The owner record is written with exclusive creation, file sync, and gate-directory sync. It is diagnostic evidence only: PID and hostname are never used to infer liveness or authorize reclamation.

The release closure rereads and byte-compares the owner record, removes `owner.json`, syncs the still-existing gate directory, and finally removes the now-empty gate directory. The active gate pathname remains occupied until the final empty-directory removal. A crash after owner removal but before directory removal leaves an empty `.gate` directory that blocks new owners. Older `.released-*` tombstones from the earlier retirement protocol are detected before acquisition and require operator inspection; they are never removed automatically.

Tests now inspect the crash-left owner record and verify that a modified owner record prevents the original release closure from removing the gate. Manual crash recovery must inspect `owner.json`; if the process crashed before the owner record was fully persisted, an empty or incomplete gate remains fail-closed and requires the same independent operator verification.

## Gate retirement ordering correction

A follow-up review identified that renaming the active gate directory to a tombstone frees the active pathname before tombstone cleanup finishes. The release protocol was corrected: verify owner bytes, unlink `owner.json`, sync the gate directory, then remove the empty gate directory and sync its parent. The active pathname therefore remains occupied throughout cleanup; interruption leaves an empty gate that fails closed. The `.released-*` scan remains as compatibility protection for tombstones created by earlier revisions.

Additional regression coverage verifies that an abandoned `.released-*` tombstone and an empty `.gate` directory left between owner unlink and directory removal both block acquisition without modifying the recovery evidence.
