# Host ByRef recovery: partial-pass panic semantics

Date: 2026-12-09

## Problem

A retry pass can contain several retained restores. If a Host callback panics partway through the pass, treating every snapshot entry as failed is inaccurate: callbacks that already returned successfully are complete, the active callback has an uncertain external outcome, and later callbacks have not run.

Keeping completed entries in the queue also causes unnecessary replay. Marking untouched entries failed hides the fact that no attempt was made.

## Behavior

The retry pass now distinguishes three groups when a callback panics:

1. Successfully returned callbacks are removed from the recovery queue.
2. The callback active at the panic boundary remains queued as `failed`, because it may have caused an external side effect before panicking.
3. Later entries remain queued as `pending`, because their callbacks were never invoked.

New tasks appended concurrently during the callback pass remain after the older retained tasks. The recovery mutex is held only while updating task state and queue membership; Host callbacks still execute outside it.

This is a conservative boundary: a panicking callback must be reconciled by the adapter before another retry if the callback may have partially published the restore.

## Regression test

`TestHostByRefRetryPanicPreservesCompletedAndUnattemptedTaskStates` constructs a three-entry pass where the first callback succeeds, the second panics, and the third is never invoked. It verifies that only entries two and three remain, with `failed` and `pending` states respectively, and verifies callback invocation counts.

## Durability boundary

This in-memory recovery queue is separate from the repository's durable Host argument transaction operation registry and staged-commit recovery flow. It does not become crash durable merely because tasks have stable in-process IDs. Durable operations must continue to use the operation ID, fingerprint, registry, staged payload, mutation manifest/receipts, and idempotent Host publisher contract. Do not serialize opaque `runtime.ArgumentReference` values.

## Validation

Go formatting and test execution remain unverified until a functioning Go 1.23 runner is available.
