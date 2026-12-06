# Host temporary cleanup across repeated context teardown

Date: 2026-12-06

## Change

Added `TestHostMemberCallCleanupRemainsRetryableAcrossRepeatedContextClose`
to `internal/interpreter/host_member_ownership_test.go`.

The regression injects two consecutive transient COM Release failures:

1. The ordinary Host invocation's temporary-argument cleanup fails and must
   retain the exact owned Variant graph in `pendingVariantCleanup`.
2. The first `EvaluationContext.Close` retries that graph, receives another
   Release failure, and must leave the context sealed but the cleanup owner
   attached for a later retry.
3. The second `Close` retries the same retained owner and completes cleanup.

The assertions verify that no successful Release is recorded before the final
retry, that the pending owner is not dropped after the first failed teardown,
and that exactly one successful Release completes the lifetime.

## Why this boundary matters

A single retry test does not prove that cleanup survives repeated transient
failures. COM Release is an external callback and can fail or panic; teardown
must not silently discard the only handle that can be used to retry. The test
therefore checks the lifecycle over multiple teardown attempts, not just one
invocation followed by one successful Close.

## Verification

The test is committed but is **not execution-verified**. Recent Actions runs
have failed before runner allocation and exposed empty job-step lists. Do not
interpret commit creation or workflow dispatch as a passing test result.
Required verification remains focused test, `gofmt`, `go test ./...`,
`go test -race -count=1 ./...`, and `go vet ./...` on a runner with visible
logs.

## Next

Continue the Host ownership audit at the external setter boundary:
Property Let/Set and Property Put/PutRef must have the same independent
argument snapshot, result/temporary ownership, panic containment, and retryable
cleanup guarantees as ordinary method invocation. Separately, give persistent
indexed external Property Get l-value index snapshots an explicit deterministic
disposal point rather than relying only on per-dispatch clones.
