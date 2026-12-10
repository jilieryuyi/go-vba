# Development handoff — 2026-12-10 mixed cleanup batch retry

## Scope

Continue P10 host-adapter teardown hardening after the stage-only cleanup batch regression. This work is limited to the host-neutral adapter and native object-reference ownership; it does not add Office-specific behavior or duplicate the existing Go Office kernel.

## Current evidence

- `TestPublicHostTransactionCloseRetainsAllFailedStageCleanupObligations` covers multiple failed Stage snapshot obligations retained across a Close retry batch.
- The adapter has separate pending queues for clone rollback handles and staged snapshots.
- Close must not invoke the underlying Host transaction Close while either queue contains an unresolved obligation.
- Recent GitHub Actions runs report failed jobs with `steps: null` and no downloadable logs. This is not source-level test evidence. No test, race, vet, or formatting pass is claimed.

## Next implementation batch

Add mixed-queue regression coverage in `host_argument_transaction_adapter_test.go` (or a focused adjacent test file):

1. Register at least one pending clone-rollback handle and at least one pending stage-snapshot cleanup value before calling public `Close`.
2. Arrange deterministic release outcomes so the first Close pass has a mixture of successful and failed entries across both queues.
3. Assert that successful entries are not replayed, failed entries remain owned by the adapter, and no obligation is lost when the two queues are drained/restored.
4. Assert that the underlying Host `Close` callback is not entered while either queue remains non-empty.
5. Retry Close and assert all remaining obligations complete exactly once, both queues drain, and Host Close runs exactly once.
6. Include a callback-enqueued cross-queue registration case if the existing fixtures can do so without relying on unsynchronized test state.

## Acceptance and validation

- Run the focused mixed-queue tests repeatedly.
- Run `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` with Go 1.23.
- Run the Windows native Automation workflow.
- Record actual runner step output. A workflow status without job steps/logs is not evidence of a test pass or a code failure.

## Ownership invariants

- Every acquired native lease has exactly one live cleanup obligation until successful Release.
- A failed cleanup remains retryable and must not be duplicated or discarded.
- Completed handles must not be re-enqueued from stale propagated errors.
- Close is a barrier: Host transaction Close occurs only after adapter-owned cleanup queues are empty.
- The adapter releases only its own callback/snapshot leases; Host-retained values and caller-owned source values remain independently owned.
