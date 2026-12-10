# Scalar Host Stage snapshot ownership

Date: 2026-12-10

## Contract clarification

The scalar `HostArgumentTransaction.Stage` callback receives a borrowed, callback-scoped snapshot. GoVBA creates an independent native-object reference tree before invoking the Host callback and releases that tree immediately after the callback returns, including error and panic paths.

A Host transaction that retains staged values after `Stage` returns must independently retain the native object references it needs. The borrowed callback value is not an ownership transfer. The transaction remains responsible for releasing its retained staging graph during Rollback or Close, with retryable cleanup if native Release fails.

The exported interface comment in `host_argument_transaction.go` now states this scalar contract explicitly, matching the existing `StageArray` contract.

## Regression coverage

Added `TestPublicHostTransactionScalarStageHostRetentionOutlivesCallbackSnapshot` to `host_argument_stage_scalar_nested_ownership_test.go`. The fixture independently clones the callback value as a Host transaction would, then verifies:

- two nested object edges are retained for the GoVBA callback snapshot and two more for the Host-owned staging copy;
- GoVBA releases only its callback-scoped two leases before `Stage` returns;
- Host-owned references remain alive until Rollback;
- Rollback releases the Host-owned references, and final source teardown balances every Retain/Release;
- adapter cleanup queues remain empty and transaction Close runs once.

Commits: `52e8a43` (regression), `974c795` (Variant empty-kind correction), `5315ba8` (public contract comment).

## Validation

Actions runs `48553367793` and `48553397496` failed before runner allocation: both Go 1.23 jobs reported `runner_id=0` and empty step arrays. Run `48553410067` was still queued for the Linux job at the time of this update; its Windows job failed with the same no-runner signature. These results provide no compiler or test output. No passing test claim is made.

## Next

Continue the native ownership audit at the external public Session boundary: model Host-retained scalar and array staging graphs across Stage error, Rollback error, Commit success/unknown outcome, and repeated Close failure. Preserve the rule that GoVBA-owned callback snapshots and adapter-owned retained staging references have separate release responsibilities.
