# Three-level Host ownership rollback

Date: 2026-12-07

## Change

Added `TestThreeLevelHostMemberResultRetentionFailureRollsBackEveryOwnershipLayer` to `internal/interpreter/host_member_ownership_test.go` (commit `3ed2dd59`).

The regression nests three Host member invocation boundaries on one EvaluationContext. The inner result is retained successfully by the inner boundary and then by the middle boundary; the third AddRef attempt, at the outer boundary, fails.

Assertions cover:
- exactly three AddRef attempts on the returned object graph;
- release of the raw result plus both successfully retained intermediate results (three Releases total);
- release of each of the three invocation scopes' independent argument snapshots;
- no stranded Variant or partial-clone cleanup obligations;
- no duplicate Release after a subsequent EvaluationContext.Close.

This extends the prior two-boundary rollback test to a three-boundary ownership chain without changing runtime implementation.

## Verification

No local Go test or gofmt result is claimed. CI runner-backed execution is required.
