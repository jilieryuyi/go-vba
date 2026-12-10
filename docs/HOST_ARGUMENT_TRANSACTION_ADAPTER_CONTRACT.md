# Host Argument Transaction Adapter Contract

Date: 2026-12-07

This document defines the concurrency and publication guarantees required of an adapter implementing `runtime.HostArgumentTransactionCoordinator` and `runtime.HostArgumentTransaction`.

## 1. Coordinator concurrency

A coordinator may be shared by multiple simultaneous VBA invocations. It must therefore synchronize access to its shared Host state and be safe when independent transactions execute Begin, Commit, Rollback, and Close concurrently. The interpreter does not provide a coordinator-wide mutex.

Do not hold a global workbook/document lock across VBA procedure execution. Begin should capture a consistent snapshot and the transaction should retain enough version information (or a native transaction token) to validate that snapshot at Commit. Use the narrowest practical lock around snapshot capture and publication.

## 2. Snapshot consistency

Begin receives the complete set of distinct Host locations used by one invocation. It must either establish a mutually consistent snapshot for all those locations or return an error without a usable transaction. Reads and array metadata reads must come from that same snapshot. Reads after Stage must observe the transaction's own staged value.

Location identity is the stable key within a coordinator/domain. Multiple ByRef arguments may alias one identity; the interpreter canonicalizes the first descriptor's opaque handle and stages that location once.

### Stage value ownership

For scalar `Stage`, the `Value` supplied by GoVBA is borrowed for the synchronous callback only. The public adapter supplies an independently retained native-object snapshot and releases that snapshot after the callback returns, including callback error and panic paths. A transaction that keeps staged data after returning must acquire its own native object references before it returns; it must not retain the borrowed callback value or assume its lease transfers to the transaction. The transaction owns and releases those retained references on Rollback or Close, and failed native releases must remain retryable.

The same ownership rule applies to `StageArray` and its metadata default value. The adapter's callback-scoped leases and the transaction's retained staging graph are separate ownership domains.

## 3. Atomic publication

Commit must validate every location in the transaction before publishing any staged write. If any snapshot version is stale, no staged write may be published, including writes to locations whose versions still match. Scalar values and array value-plus-metadata replacements participate in the same all-or-nothing commit.

For optimistic concurrency, compare all captured versions while holding the publication lock, then publish the complete write set and advance versions before releasing that lock. Equivalent native Host transactions are acceptable. Never validate and publish each location independently; that creates partial-commit windows.

## 4. External Host changes and version domains

The adapter's conflict detector must account for changes that do not originate in GoVBA. Examples include direct user edits in Excel/Word, another VBA project, an add-in, another Automation client, recalculation/event handlers, and background synchronization performed by the Host.

A version token is useful only if every writer that can affect the represented value participates in its invalidation domain. Incrementing an adapter-local counter only when this adapter writes is insufficient: it misses external edits and can allow stale ByRef values to overwrite newer user data.

For each location identity, document what the version represents and how external changes are observed. Acceptable mechanisms depend on the Host and may include native revision tokens, event-driven invalidation combined with conservative resnapshotting, serialized access through a single owning session, or refusing transactional ByRef support where reliable conflict detection is impossible. Event notifications alone may be delayed, coalesced, or absent during some operations; they must not be treated as a universal write-ahead log.

If the Host cannot expose a reliable revision token and the adapter cannot observe every relevant writer, it must not claim optimistic conflict detection. Prefer an explicit unsupported-capability error or a clearly weaker, separately documented mode over silently overwriting external changes.

For Excel, define location granularity precisely (for example, a cell, a contiguous range, a table row, or a workbook-level object). Structural edits, sheet rename/delete, formula recalculation, and workbook replacement may invalidate a location even when its textual address remains unchanged. Identity should therefore be tied to stable object/session identity plus a generation token, not just an address string.

## 5. Error classification

- Definite version/snapshot conflict: wrap `runtime.ErrHostArgumentTransactionConflict`. No transaction writes were published.
- Other definite Commit failure: return an error only when no transaction writes were published.
- Ambiguous publication (for example, a transport failure after dispatch where the Host may have committed): wrap `runtime.ErrHostArgumentCommitOutcomeUnknown`. The interpreter will not retry Commit or issue Rollback after Commit has been invoked.
- A panic during Commit is also treated as an unknown outcome. Adapters should avoid panicking and must not assume the interpreter can safely retry.

Use `errors.Is` for sentinel classification; do not require callers to parse error text.

## 6. Lifecycle and cleanup

Rollback is only called for failures before Commit is attempted. It should discard staged state and release transaction-local resources. Close is called once after the terminal operation and must release remaining resources without changing the already established publication outcome. A Close error is reported independently; it must not undo a successful Commit.

If Begin returns both a non-nil transaction and an error, the interpreter calls Close on that partial handle once and does not call Rollback. If Begin panics before returning a handle, the coordinator owns cleanup of resources acquired before the panic.

## 7. Concurrency test matrix for adapters

An adapter should test at least:

1. Two transactions snapshot the same location; the first commits and the second reports a conflict without overwriting the first value.
2. Two transactions snapshot disjoint locations; both can commit without false conflicts.
3. A transaction stages multiple locations; a conflict on one location prevents every staged write from publishing.
4. Concurrent commits on the same coordinator do not race, lose updates, or expose partially published multi-location writes.
5. Array values and declaration metadata remain an indivisible pair under concurrent updates.
6. Commit success followed by Close failure leaves the published Host state intact.

Additional external-writer tests should simulate a user edit, a second Automation client, a recalculation/event-driven value change, and a structural workbook change between Begin and Commit. Each case must either produce a definite conflict or an explicitly documented unsupported/unknown result; none may silently publish a stale snapshot.

The in-repository atomic coordinator is a test double, not a production Office adapter. Real Excel/Word integration must validate the actual Host's threading/apartment rules and transaction capabilities; if the Host offers no atomic multi-location primitive, the adapter must explicitly define a safe strategy rather than claiming atomicity it cannot provide.
