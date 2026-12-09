# Development addendum — Host ByRef recovery task ID exhaustion

Date: 2026-12-09

## Problem

The Host ByRef compensation task ID generator previously incremented a uint64 and skipped zero after wraparound. Once the maximum value was reached, the next task could receive ID 1 again. A still-pending task with ID 1 would then make task-specific recovery ambiguous.

## Change

- Recovery task IDs are now monotonic and never wrap.
- Zero is a reserved exhausted-ID sentinel; exhaustion is sticky.
- The final non-zero ID remains allocatable.
- If a later rollback must be retained after ID exhaustion, its callback is still retained in the recovery queue. The writeback error additionally reports `ErrHostByRefCompensationIDExhausted`.
- Bulk retry continues to process retained tasks. Task-specific retry continues to reject ID zero, since it is intentionally not a public task identifier.

## Regression coverage

`TestHostByRefRecoveryTaskIDsNeverWrapOrReuse` checks the final valid ID, sticky exhaustion, and repeated allocation after exhaustion.

## Validation

The implementation and regression test were committed to `main`. Existing Actions runs have been failing without usable job-step metadata or downloadable logs, so this change is not represented as CI-verified.
