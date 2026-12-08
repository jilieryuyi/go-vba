# Development plan addendum — teardown dependency gates

Date: 2026-12-09

## P10-14 — cleanup dependency audit

- [x] Record the owner and dependent-resource relationship for Host leases, enumerators, transactions, class instances, files, frames, Variants, clones, l-value snapshots, Static environments, and root/module environments.
- [x] Specify retry, callback-reentrancy, error-aggregation, and dependency-order invariants.
- [x] Identify existing class/Host cleanup gates without overstating their validation.
- [ ] Trace the concrete EvaluationContext.Close phase order against the matrix.
- [ ] Add failure-injection tests for each uncovered dependency edge.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, race, vet, and formatting on a functioning runner.

## P10-15 — file and frame teardown dependency gates

- [ ] Inspect CloseAllFiles and verify failed stream close retains the exact file slot and is retried without reopening/replaying I/O.
- [ ] Verify a file-close failure does not release a frame/environment that still owns file-backed resources.
- [ ] Inject frame-owned object release failure and verify the frame remains reachable for retry.
- [ ] Verify successful cleanup branches can still progress when independent of the failed file/frame branch.
- [ ] Verify callbacks that enqueue additional cleanup work prevent premature context closure.
- [ ] Add focused tests before changing teardown ordering; do not add a blanket early return without a proven dependency edge.
- [ ] Run focused, full, race, vet, gofmt, and Windows Automation validation when CI provides usable runner logs.
