# Development plan addendum — 2026-12-09: context teardown interleaving

## Completed regression coverage
- Concurrent retries of one partially disposed class instance are serialized; the losing caller receives `ErrClassInstanceDisposalInProgress`.
- `EvaluationContext.Close` invoked while an explicit class disposal callback is blocked returns `ErrClassInstanceCleanupPending`, retains the instance in the registry, and succeeds on a later retry after disposal completes.
- Multi-node object cycles with multiple independently failing cleanup resources retain retryable state and do not rerun `Class_Terminate`.

## Remaining work
1. Restore GitHub Actions runner execution. Recent jobs finish before runner assignment and expose no step summaries or artifacts.
2. Run the full Linux suite, race detector, vet, and Windows suite once runners are available.
3. Add registry-level assertions for each failed node in a multi-node cycle, not only the final disposed state.
4. Audit context lifecycle synchronization boundaries. The new interleaving test covers one supported teardown handoff, not unrestricted concurrent EvaluationContext use.
