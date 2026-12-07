# Nested Host partial-clone rollback — 2026-12-07

Added `internal/interpreter/host_member_partial_clone_depth_test.go`.

`TestNestedHostMemberPartialCloneFailureAtEveryDepthRollsBackOwnership` builds a four-level nested Host member invocation and injects the same AddRef failure at each retention boundary. Unlike the existing nil-result failure matrix, this adapter failure returns both a non-nil cloned object and an error, representing a partially acquired Automation reference.

Each case asserts that the partial clone and every previously retained intermediate result are released exactly once, no pending cleanup remains after successful rollback, and a later `EvaluationContext.Close` does not double-release any reference.

Commit: `5d21965952e047f6ec9a8684c48929dbb45c3409`.

Validation is not yet confirmed. No local Go toolchain is available in this session, and recent Actions runs have failed before runner allocation with empty job-step metadata. Do not treat this regression as passing until a runner-backed Go test job executes it.
