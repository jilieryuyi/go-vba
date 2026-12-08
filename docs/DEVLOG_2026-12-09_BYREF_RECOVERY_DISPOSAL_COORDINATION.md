# ByRef recovery and Class disposal coordination

Date: 2026-12-09

## Problem

A Class instance could enter disposal while Host ByRef compensation restores were still retained or while a retry callback was executing. Releasing fields and marking the object disposed in that state would invalidate the recovery manager's backing instance and make later retries unsafe.

## Change

- Add a recovery-shutdown gate serialized by the ByRef recovery mutex.
- Disposal refuses to start while any compensation task is pending or a retry pass is active.
- Once disposal owns the shutdown gate, new retry passes are rejected until the disposal attempt finishes.
- The gate is released on every return path, so a caller can retry compensation and then retry disposal.
- Export typed sentinel errors from the interpreter and public govba package.
- Add regressions proving pending work blocks disposal without invoking Class_Terminate or releasing fields, and active retries block shutdown.

## Contract

- Pending compensation: return ErrClassInstanceByRefRecoveryPending; instance storage and task queue remain available for recovery.
- Active retry or existing shutdown: return ErrClassInstanceByRefRecoveryInProgress.
- After all restores succeed, a subsequent ReleaseObject can complete normal teardown.

## Verification boundary

Commits are recorded, but Go 1.23 CI must provide actual runner steps and test logs before this change is described as passing.
