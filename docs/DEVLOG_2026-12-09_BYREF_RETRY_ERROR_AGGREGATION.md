# ByRef compensation retry error aggregation

Date: 2026-12-09

## Problem

A retry pass can encounter an ordinary Host write error and then panic in a later compensation callback. The recovery defer correctly retains the earlier failed task, marks the panicking task as failed with an uncertain outcome, and leaves unattempted tasks pending. However, the returned error previously contained only the panic wrapper. That discarded the earlier callback error from the immediate error chain even though it remained visible in task diagnostics.

## Change

- Keep the retry pass's ordinary callback failures in scope for panic recovery.
- When a later callback panics, join the already observed write errors with HostByRefCompensationPanicError.
- Preserve the existing task-state behavior: completed tasks are removed, earlier failed tasks remain failed, the panicking task is marked failed with panic classification, and later tasks remain pending.
- Add a regression with three tasks covering error → panic → unattempted.

## Acceptance

- errors.Is finds the ordinary callback error after the later panic.
- errors.As still finds *HostByRefCompensationPanicError and its argument index/original panic value.
- Task snapshots preserve all three distinct outcomes and attempt counts.

## Verification boundary

The regression has been committed but must not be described as passing until a Go 1.23 Actions runner executes the test suite and provides usable logs. Earlier workflow failures had no allocated runner and no test steps.
