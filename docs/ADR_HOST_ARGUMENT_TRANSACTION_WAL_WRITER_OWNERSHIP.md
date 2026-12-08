# ADR: Host Argument Transaction WAL Writer Ownership

- Status: Proposed, not implemented
- Date: 2026-12-08
- Scope: `HostArgumentTransactionRegistryWAL` and `WALHostArgumentTransactionOperationRegistry`

## Context

The WAL currently coordinates handles that share a path inside one Go process. Its mutex registry is not an operating-system lock. Two independent processes can both refresh the same sequence number and append concurrently; the append-only frame format does not make a multi-write frame atomic. The WAL therefore must not be described as multi-process safe.

The staging payload store has a separate no-replace publication strategy. That does not make the WAL safe for concurrent writers and does not atomically couple a Host side effect with a WAL record.

## Required behavior

1. Permit multiple WAL/registry handles in one process to share one writer lease and the existing in-process path mutex.
2. Permit at most one process to own a WAL path for writing.
3. Acquire ownership before opening/replaying the journal; reject a second process before it can repair a torn tail or append.
4. Release ownership only after all handles in the process have closed.
5. Never automatically steal an apparently stale lease. A crash can leave an ownership marker behind; automatic PID-based reclamation is unsafe across PID namespaces, containers, hosts, and PID reuse.
6. Provide a documented operator procedure to verify the former owner is stopped, inspect the marker, and remove it before reopening.
7. Keep the lock on the same local filesystem as the WAL. Network filesystems and distributed multi-host writers remain unsupported unless separately validated.

## Candidate implementation

Use a sibling exclusive-create ownership marker (for example, `<wal>.writer-lock`) created with `O_CREATE|O_EXCL`. Store a small versioned record containing process ID, hostname, process start metadata when available, and canonical WAL path. A process-local reference-counted manager shares the marker between multiple handles in that process.

This is deliberately fail-closed: a pre-existing marker blocks opening and reports its contents. The library must not delete it merely because its PID appears absent. The final in-process handle removes the marker only if the marker still matches the lease created by that process.

Before adoption, implementation must cover:
- marker creation races and partial marker writes;
- cleanup if WAL open/replay fails after lease acquisition;
- symlink canonicalization and path replacement;
- close idempotency and multiple handles;
- process crash leaving a stale marker;
- Windows and Unix file semantics;
- permission mode and directory durability;
- tests with independent child processes proving one owner wins and a competing process fails before touching the WAL.

## Safety boundary

Even with exclusive WAL ownership, the library cannot guarantee exactly-once external Host effects. The Host adapter must use the stable operation ID as an idempotency key and reconcile its authoritative transaction log. The WAL lease protects journal integrity; it is not a distributed transaction coordinator.

## Decision gate

Do not enable multi-process WAL support until the independent-process tests pass on Linux and Windows CI. Until then, keep the current API documentation explicit: one process owns a WAL path for writing.
